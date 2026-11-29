// 文言の一式の検査(ADR-028)。make check-catalogs が呼ぶ。標準ライブラリだけを使う。
//
//	go run scripts/check-catalogs.go <文言の一式を置いたディレクトリ>...
//
// ディレクトリは、ja.json と en.json を持つ。次のどれかがあると、失敗する。出力の行に、種類の印を付ける。
//   - [missing-key]          一方の言語の、文言の一式にしかないキー。
//   - [placeholder-mismatch] 同じキーの文言で、差し込みの印の名前の集まりが、言語の間で異なるもの。
//   - [japanese-in-english]  英語の文言の一式の文言で、日本語の文字(漢字、ひらがな、カタカナ)を含むもの。
//   - [unreadable]           ファイルが、キーから文字列への、1段の対応として読めないもの(同じキーが、2回あるものを含む)。
//
// 検査の記録(docs/dependency-check-log.md)には、追記しない。記録の対象は、依存規則の違反である。
//
// 差し込みの印の解釈は、サーバー(adapter/smtpmail の fill)と、クライアント(ui/catalog.ts の format)と、
// 同じ形である。3箇所は、同じ見本で確かめる。次の形で実行すると、見本の template から取り出した名前を、
// 見本の names と比べる(make check-catalogs-selftest が呼ぶ)。
//
//	go run scripts/check-catalogs.go -format-samples <見本のファイル>
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// placeholder は、差し込みの印の形である。{ と } の間に、英字で始まる英数字の名前を置く。
var placeholder = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9]*)\}`)

// japaneseScripts は、日本語の文字として検出する、文字の種類である。
// サーバーの検査(gosmopolitan の watch-for-scripts)と、同じ名前で書く。
var japaneseScripts = []*unicode.RangeTable{unicode.Han, unicode.Hiragana, unicode.Katakana}

func main() {
	args := os.Args[1:]
	if len(args) == 2 && args[0] == "-format-samples" {
		if err := checkFormatSamples(args[1]); err != nil {
			fmt.Fprintln(os.Stderr, "check-catalogs:", err)
			os.Exit(1)
		}
		fmt.Println("check-catalogs: 差し込みの印の解釈は、見本と一致しました。")
		return
	}
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(os.Stderr, "usage: check-catalogs <文言の一式を置いたディレクトリ>...")
		fmt.Fprintln(os.Stderr, "       check-catalogs -format-samples <見本のファイル>")
		os.Exit(2)
	}

	violations, keys := 0, 0
	for _, dir := range args {
		found, count := checkDir(dir)
		for _, v := range found {
			fmt.Println("check-catalogs: " + v)
		}
		violations += len(found)
		keys += count
	}
	if violations > 0 {
		fmt.Fprintf(os.Stderr, "check-catalogs: 失敗しました(%d 件)。2つの言語の、文言の一式を、揃えてください。\n", violations)
		os.Exit(1)
	}
	fmt.Printf("check-catalogs: 文言の一式は、揃っています(%d 組、キー %d 件)。\n", len(args), keys)
}

// checkDir は、ディレクトリの ja.json と en.json を比べ、違反と、キーの数を返す。
func checkDir(dir string) (violations []string, keys int) {
	jaPath, enPath := filepath.Join(dir, "ja.json"), filepath.Join(dir, "en.json")
	ja, jaErr := readCatalog(jaPath)
	en, enErr := readCatalog(enPath)
	if jaErr != nil {
		violations = append(violations, fmt.Sprintf("[unreadable] %s: %v", jaPath, jaErr))
	}
	if enErr != nil {
		violations = append(violations, fmt.Sprintf("[unreadable] %s: %v", enPath, enErr))
	}
	if jaErr != nil || enErr != nil {
		return violations, 0
	}

	for _, key := range sortedKeys(ja) {
		enText, ok := en[key]
		if !ok {
			violations = append(violations, fmt.Sprintf("[missing-key] %s: キー %q が、ありません(%s には、あります)", enPath, key, jaPath))
			continue
		}
		jaNames, enNames := placeholderNames(ja[key]), placeholderNames(enText)
		if !slices.Equal(jaNames, enNames) {
			violations = append(violations, fmt.Sprintf("[placeholder-mismatch] %s: キー %q の、差し込みの印が、言語の間で異なります(ja: %v、en: %v)", dir, key, jaNames, enNames))
		}
	}
	for _, key := range sortedKeys(en) {
		if _, ok := ja[key]; !ok {
			violations = append(violations, fmt.Sprintf("[missing-key] %s: キー %q が、ありません(%s には、あります)", jaPath, key, enPath))
		}
		if containsJapanese(en[key]) {
			violations = append(violations, fmt.Sprintf("[japanese-in-english] %s: キー %q の文言が、日本語の文字を含みます", enPath, key))
		}
	}
	return violations, len(ja)
}

// readCatalog は、文言の一式を、キーから文字列への、1段の対応として読む。
func readCatalog(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("ファイルを、読めません")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return nil, errors.New("JSON のオブジェクトでは、ありません")
	}
	texts := map[string]string{}
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return nil, errors.New("JSON として、読めません")
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, errors.New("JSON として、読めません")
		}
		valueToken, err := dec.Token()
		if err != nil {
			return nil, errors.New("JSON として、読めません")
		}
		text, ok := valueToken.(string)
		if !ok {
			return nil, fmt.Errorf("キー %q の値が、文字列では、ありません", key)
		}
		if _, dup := texts[key]; dup {
			return nil, fmt.Errorf("キー %q が、2回あります", key)
		}
		texts[key] = text
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') {
		return nil, errors.New("JSON として、読めません")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("JSON の値の後ろに、余分な内容があります")
	}
	return texts, nil
}

// placeholderNames は、文言の中の、差し込みの印の名前を、重複を除き、並べ替えて返す。
func placeholderNames(text string) []string {
	names := []string{}
	for _, match := range placeholder.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(names, match[1]) {
			names = append(names, match[1])
		}
	}
	sort.Strings(names)
	return names
}

func containsJapanese(text string) bool {
	for _, r := range text {
		if unicode.IsOneOf(japaneseScripts, r) {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// checkFormatSamples は、見本の template から取り出した名前が、見本の names と一致することを確かめる。
func checkFormatSamples(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("見本を、読めません: %s", path)
	}
	var samples []struct {
		Template string   `json:"template"`
		Names    []string `json:"names"`
	}
	if err := json.Unmarshal(data, &samples); err != nil {
		return fmt.Errorf("見本を、JSON として読めません: %s", path)
	}
	if len(samples) == 0 {
		return fmt.Errorf("見本が、ありません: %s", path)
	}
	for _, sample := range samples {
		if sample.Names == nil {
			return fmt.Errorf("見本に、names がありません: template %q", sample.Template)
		}
		if got := placeholderNames(sample.Template); !slices.Equal(got, sample.Names) {
			return fmt.Errorf("差し込みの印の解釈が、見本と異なります: template %q、取り出した名前 %v、見本の names %v", sample.Template, got, sample.Names)
		}
	}
	return nil
}
