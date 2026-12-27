package httpapi

import (
	"io/fs"
	"net/http"
	"path"
)

// staticFiles は、端末の配布物を渡す。ファイルの受け渡しであり、口を通さない(ADR-0001「決定」の「適用する範囲」)。
func staticFiles(dir string) http.Handler {
	return http.FileServer(noListing{files: http.Dir(dir)})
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
