package httpapi

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// assetsPath は、ビルドが、中身から作った名前を付けて、プログラムと見た目を置く場所。ほかのファイルを、置かない(ADR-0003「帰結」)。
const assetsPath = "/assets/"

// assetsCacheControl は、assetsPath の下の応答の指定。1年の間、確かめずに、使ってよい。中身が変わると、名前が変わるためである。
const assetsCacheControl = "max-age=31536000"

// staticFiles は、端末の配布物を渡す。ファイルの受け渡しであり、口を通さない(ADR-0001「決定」の「適用する範囲」)。
//
// プログラムと見た目だけは、保たせない指定(noStore)を、保たせる指定に替える(CMN-15)。画面の入り口は、替えない。
func staticFiles(dir string) http.Handler {
	files := http.FileServer(noListing{files: http.Dir(dir)})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, assetsPath) {
			w = &assetWriter{ResponseWriter: w}
		}
		files.ServeHTTP(w, r)
	})
}

// assetWriter は、ファイルを渡せた応答に限って、保たせる指定に替える、応答の書き込み先。
//
// 状態コードが決まる時点で、替える。経路だけで替えると、転送と、渡せなかった応答も、保たせることになるためである。
type assetWriter struct {
	http.ResponseWriter
}

// WriteHeader は、http.ResponseWriter を実装する。
func (a *assetWriter) WriteHeader(status int) {
	switch status {
	// 304 の指定は、ブラウザが保ったものの指定を、置き換える。
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		a.Header().Set("Cache-Control", assetsCacheControl)
	}
	a.ResponseWriter.WriteHeader(status)
}

// noListing は、index.html のないディレクトリを、ないものとして扱う。ディレクトリの一覧を、返さないためである。
type noListing struct {
	files http.FileSystem
}

// Open は、http.FileSystem を実装する。
func (n noListing) Open(name string) (http.File, error) {
	file, err := n.files.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if info.IsDir() {
		index, err := n.files.Open(path.Join(name, "index.html"))
		if err != nil {
			_ = file.Close()
			return nil, fs.ErrNotExist
		}
		_ = index.Close()
	}
	return file, nil
}
