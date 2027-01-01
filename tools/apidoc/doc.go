package main

// document は、ドキュメントの内容。並びは、書き出す順である。
type document struct {
	operations []operation
	// unknown は、定められていない経路への応答。
	unknown []failure
	// constants は、すべての操作に共通する値。
	constants []constantValue
	// failures は、操作に現れる、エラーの符号の一覧。
	failures []failure
	// fieldCodes は、項目ごとの理由の符号。
	fieldCodes []failure
	// types は、応答と、配信のデータの形。
	types []structType
	// errorType は、エラーの応答の形の名前。
	errorType string
}

// constantValue は、ソースコードの定数。
type constantValue struct{ label, value, note string }

// operation は、1つの経路。
type operation struct {
	title, method, path string
	note                string
	// header は、要る、固定のヘッダーの名前。要らない場合は、空である。
	header      string
	login       bool
	pathParams  []string
	queryParams []queryParam
	body        *structType
	// status と response は、成功の応答の、状態コードと、形の名前。
	status   int64
	response string
	// cookie は、成功の応答が、Cookie に行うこと。ない場合は、空である。
	cookie   string
	stream   *stream
	failures []failure
}

type queryParam struct {
	name string
	// optional は、指定がないことを、空の文字列と、見分けているかを示す。
	optional bool
}

// stream は、WebSocket の接続で届けるもの。
type stream struct {
	messages   []string
	closeCodes []failure
}

// failure は、エラーの応答、項目ごとの理由、接続を閉じる符号の、1つ。
type failure struct {
	status     int64
	code, note string
}

type structType struct {
	name, note string
	fields     []field
}

type field struct {
	name, typ, note string
	// ref は、typ が含む、データの形の名前。
	ref string
	// omitted は、値がない場合に、項目そのものが、省かれるかを示す。
	omitted bool
}
