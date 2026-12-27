package pgstore

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 出力ポート MessageStore の、操作の約束を確かめる(ADR-0001「決定」)。

// CNV-05: 会話は、最初のメッセージを保管した時点で、成立する。保管先が、識別子を割り当てる。
func TestSaveEstablishesConversation(t *testing.T) {
	s := openTestStore(t)
	a, b, pair := newPair(t)

	if _, found, err := s.FindByPair(ctx, pair); err != nil || found {
		t.Fatalf("保管の前に、会話が成立している: %v %v", found, err)
	}

	draft := newDraft(t, a, "最初のメッセージ")
	msg, created, err := s.Save(ctx, pair, draft)
	if err != nil || !created {
		t.Fatalf("保管できない: created=%v err=%v", created, err)
	}
	if msg.Position != 1 || msg.Sender != a || msg.Body != draft.Body || !msg.SentAt.Equal(draft.SentAt) {
		t.Errorf("保管したメッセージが違う: %+v", msg)
	}
	// 識別子は、UUID の文字列の形(小文字)で読める。
	if _, err := domain.ParseConversationID(msg.Conversation.String()); err != nil {
		t.Errorf("会話の識別子の形が違う: %q", msg.Conversation.String())
	}

	conv, found, err := s.FindByPair(ctx, pair)
	if err != nil || !found {
		t.Fatalf("成立した会話を、2人の組から引けない: %v %v", found, err)
	}
	if conv.ID != msg.Conversation || conv.Pair != pair {
		t.Errorf("引いた会話が違う: %+v", conv)
	}
	// 2人を、逆の順に渡して作った組でも、同じ会話を引ける。
	if conv, found, err := s.FindByPair(ctx, mustPair(t, b, a)); err != nil || !found || conv.ID != msg.Conversation {
		t.Errorf("逆の順の組から、引けない: %v %v", found, err)
	}

	conv, found, err = s.Find(ctx, msg.Conversation)
	if err != nil || !found {
		t.Fatalf("成立した会話を、識別子から引けない: %v %v", found, err)
	}
	if conv.ID != msg.Conversation || conv.Pair != pair {
		t.Errorf("引いた会話が違う: %+v", conv)
	}
}

// 存在しない識別子の会話は、エラーとせず、found が false になる。
func TestFindUnknownConversation(t *testing.T) {
	s := openTestStore(t)
	id, err := domain.ParseConversationID(newUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.Find(ctx, id); err != nil || found {
		t.Errorf("存在しない会話の結果が違う: %v %v", found, err)
	}
}

// MSG-07: 順序は、会話ごとの、1 から始まる連番であり、保管した順に、1ずつ増える。会話は、1つのままである。
func TestSaveAssignsPositionsInOrder(t *testing.T) {
	s := openTestStore(t)
	a, b, pair := newPair(t)
	// 別の会話の順序に、依らない。
	_, _, other := newPair(t)
	mustSave(t, s, other, newDraft(t, other.Low(), "別の会話"))
	mustSave(t, s, other, newDraft(t, other.Low(), "別の会話"))

	var conv domain.ConversationID
	for i, sender := range []domain.UserID{a, b, b, a} {
		msg := mustSave(t, s, pair, newDraft(t, sender, "メッセージ"))
		if want := domain.Position(i + 1); msg.Position != want {
			t.Fatalf("%d 件目の順序が違う: got %d, want %d", i+1, msg.Position, want)
		}
		if i == 0 {
			conv = msg.Conversation
		} else if msg.Conversation != conv {
			t.Fatalf("%d 件目が、別の会話に入った", i+1)
		}
	}
}

// MSG-07: 渡した日時と、本文を、そのまま保管する。日時は、時刻の基準に依らない時点として、読める。
func TestSaveKeepsSentAtAndBody(t *testing.T) {
	s := openTestStore(t)
	a, _, pair := newPair(t)
	// ミリ秒までの値と、協定世界時でない基準を持つ時刻。
	sentAt := time.Date(2026, 12, 27, 21, 30, 45, 123000000, time.FixedZone("JST", 9*60*60))
	// 前後の空白、改行、基本多言語面の外の文字を含む本文。揃えずに、保管する。
	const body = "  こんにちは\n\t😀 world  \n"
	draft := domain.Draft{Sender: a, SendID: newSendID(t), Body: mustBody(t, body), SentAt: sentAt}

	saved := mustSave(t, s, pair, draft)
	msgs, _, _ := mustHistory(t, s, saved.Conversation, nil, 50)
	if len(msgs) != 1 {
		t.Fatalf("履歴の件数が違う: %d", len(msgs))
	}
	for name, got := range map[string]domain.Message{"保管の結果": saved, "履歴": msgs[0]} {
		if !got.SentAt.Equal(sentAt) || got.SentAt.Location() != time.UTC {
			t.Errorf("%sの日時が違う: got %v, want %v(協定世界時)", name, got.SentAt, sentAt)
		}
		if got.Body.String() != body {
			t.Errorf("%sの本文が違う: %q", name, got.Body.String())
		}
		if got.Conversation != saved.Conversation || got.Position != 1 || got.Sender != a {
			t.Errorf("%sの内容が違う: %+v", name, got)
		}
	}
}

// MSG-08: 同じ送信者の、同じ送信の識別子のメッセージを、既に保管していた場合は、新たに保管せず、最初に保管したメッセージを返す。
// 2人の組と、本文が、先の保管と異なっていても、同じ送信として扱い、会話を成立させない(CNV-05)。
func TestSaveSameSendReturnsFirstMessage(t *testing.T) {
	s := openTestStore(t)
	a, b, pair := newPair(t)
	first := newDraft(t, a, "最初の本文")
	saved := mustSave(t, s, pair, first)

	// 同じ会話へ、本文と日時を変えて、送り直す。
	again := domain.Draft{Sender: a, SendID: first.SendID, Body: mustBody(t, "変えた本文"), SentAt: baseTime.Add(time.Hour)}
	msg, created, err := s.Save(ctx, pair, again)
	if err != nil || created {
		t.Fatalf("同じ送信の結果が違う: created=%v err=%v", created, err)
	}
	wantSameMessage(t, msg, saved)

	// 別の相手へ、送り直す。会話は、成立しない。
	c := newUser(t, "c")
	otherPair := mustPair(t, a, c)
	msg, created, err = s.Save(ctx, otherPair, again)
	if err != nil || created {
		t.Fatalf("別の相手への、同じ送信の結果が違う: created=%v err=%v", created, err)
	}
	wantSameMessage(t, msg, saved)
	if _, found, err := s.FindByPair(ctx, otherPair); err != nil || found {
		t.Errorf("同じ送信を、別の相手に送り直して、会話が残った: %v %v", found, err)
	}

	// 送信者が異なれば、同じ送信の識別子でも、別の送信である。
	byOther := domain.Draft{Sender: b, SendID: first.SendID, Body: mustBody(t, "相手の本文"), SentAt: baseTime}
	if msg := mustSave(t, s, pair, byOther); msg.Position != 2 {
		t.Errorf("送信者が異なる送信の順序が違う: %d", msg.Position)
	}

	msgs, _, _ := mustHistory(t, s, saved.Conversation, nil, 50)
	wantPositions(t, msgs, 1, 2)
	if msgs[0].Body.String() != "最初の本文" {
		t.Errorf("最初に保管した本文が、変わっている: %q", msgs[0].Body.String())
	}
}

func wantSameMessage(t *testing.T, got, want domain.Message) {
	t.Helper()
	if got.Conversation != want.Conversation || got.Position != want.Position || got.Sender != want.Sender ||
		got.Body != want.Body || !got.SentAt.Equal(want.SentAt) {
		t.Errorf("最初に保管したメッセージと違う: got %+v, want %+v", got, want)
	}
}

// CNV-05: 双方が、同時に、最初のメッセージを送ると、会話が1つで、両方が入る。
func TestSaveConcurrentFirstMessages(t *testing.T) {
	s := openTestStore(t)
	// 同時になる機会を増やすために、新しい2人で、繰り返す。
	for round := 0; round < 20; round++ {
		a, b, pair := newPair(t)
		drafts := []domain.Draft{newDraft(t, a, "a から"), newDraft(t, b, "b から")}
		results := saveConcurrently(t, s, []domain.Pair{pair, pair}, drafts)

		if results[0].msg.Conversation != results[1].msg.Conversation {
			t.Fatalf("会話が、2つ成立した")
		}
		for i, r := range results {
			if !r.created {
				t.Errorf("%d 件目が、新たに保管したことに、なっていない", i)
			}
		}
		msgs, more, _ := mustHistory(t, s, results[0].msg.Conversation, nil, 50)
		wantPositions(t, msgs, 1, 2)
		if more {
			t.Errorf("より古いメッセージが、残っていることになっている")
		}
	}
}

// MSG-07: 同じ会話への、同時の保管でも、順序は、重複せず、1ずつ増える。
func TestSaveConcurrentPositions(t *testing.T) {
	s := openTestStore(t)
	a, b, pair := newPair(t)
	const n = 20
	pairs := make([]domain.Pair, n)
	drafts := make([]domain.Draft, n)
	for i := range drafts {
		sender := a
		if i%2 == 1 {
			sender = b
		}
		pairs[i], drafts[i] = pair, newDraft(t, sender, "同時のメッセージ")
	}
	results := saveConcurrently(t, s, pairs, drafts)

	seen := make(map[domain.Position]bool)
	for _, r := range results {
		if !r.created {
			t.Errorf("新たに保管したことに、なっていない")
		}
		if seen[r.msg.Position] {
			t.Errorf("順序が、重複している: %d", r.msg.Position)
		}
		seen[r.msg.Position] = true
	}
	msgs, _, _ := mustHistory(t, s, results[0].msg.Conversation, nil, 50)
	wantPositions(t, msgs, 1, n)
}

// MSG-08: 同じ送信の識別子を持つ要求が、同時に届いても、保管するメッセージは、1つである。
func TestSaveConcurrentSameSend(t *testing.T) {
	s := openTestStore(t)
	for round := 0; round < 10; round++ {
		a, _, pair := newPair(t)
		const n = 8
		draft := newDraft(t, a, "同じ送信")
		pairs := make([]domain.Pair, n)
		drafts := make([]domain.Draft, n)
		for i := range drafts {
			pairs[i], drafts[i] = pair, draft
		}
		results := saveConcurrently(t, s, pairs, drafts)

		createdCount := 0
		for _, r := range results {
			if r.created {
				createdCount++
			}
			wantSameMessage(t, r.msg, results[0].msg)
		}
		if createdCount != 1 {
			t.Errorf("新たに保管した数が違う: got %d, want 1", createdCount)
		}
		msgs, _, _ := mustHistory(t, s, results[0].msg.Conversation, nil, 50)
		wantPositions(t, msgs, 1, 1)
	}
}

// MSG-08、CNV-05: 同じ送信を、同時に、別の相手へ送っても、保管するメッセージは、1つであり、成立する会話も、1つである。
func TestSaveConcurrentSameSendToDifferentPartners(t *testing.T) {
	s := openTestStore(t)
	for round := 0; round < 10; round++ {
		a := newUser(t, "a")
		pairs := []domain.Pair{mustPair(t, a, newUser(t, "b")), mustPair(t, a, newUser(t, "c"))}
		draft := newDraft(t, a, "同じ送信")
		results := saveConcurrently(t, s, pairs, []domain.Draft{draft, draft})

		if results[0].created == results[1].created {
			t.Fatalf("新たに保管したのが、1つではない: %v %v", results[0].created, results[1].created)
		}
		wantSameMessage(t, results[1].msg, results[0].msg)
		established := 0
		for _, pair := range pairs {
			_, found, err := s.FindByPair(ctx, pair)
			if err != nil {
				t.Fatal(err)
			}
			if found {
				established++
			}
		}
		if established != 1 {
			t.Errorf("成立した会話の数が違う: got %d, want 1", established)
		}
	}
}

type saveResult struct {
	msg     domain.Message
	created bool
}

// saveConcurrently は、保管を、同時に始めて、結果を、渡した順に返す。
func saveConcurrently(t *testing.T, s *Store, pairs []domain.Pair, drafts []domain.Draft) []saveResult {
	t.Helper()
	results := make([]saveResult, len(drafts))
	errs := make([]error, len(drafts))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range drafts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i].msg, results[i].created, errs[i] = s.Save(ctx, pairs[i], drafts[i])
		}()
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("%d 件目の保管に、失敗した: %v", i, err)
		}
	}
	return results
}

// CNV-05: 最初のメッセージを保管できなかった場合、会話は、成立しない。エラーの文面に、本文を含めない(CMN-04)。
func TestSaveFailureLeavesNoConversation(t *testing.T) {
	s := openTestStore(t)
	a, _, pair := newPair(t)
	// 保管先が受け付けない文字(U+0000)を含む本文で、メッセージの保管だけを、失敗させる。
	// 検証を通らない本文であるため、再現のための関数で作る。
	const secret = "本文の中の文字列"
	draft := domain.Draft{Sender: a, SendID: newSendID(t), Body: domain.RestoreBody(secret + "\x00"), SentAt: baseTime}

	_, created, err := s.Save(ctx, pair, draft)
	if err == nil || created {
		t.Fatalf("保管が、失敗しなかった: created=%v", created)
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("エラーの文面に、本文が含まれている: %v", err)
	}
	if _, found, err := s.FindByPair(ctx, pair); err != nil || found {
		t.Errorf("保管に失敗して、会話が残った: %v %v", found, err)
	}

	// 失敗の後に、同じ2人で、保管できる。順序は、1 から始まる。
	if msg := mustSave(t, s, pair, newDraft(t, a, "やり直し")); msg.Position != 1 {
		t.Errorf("やり直した保管の順序が違う: %d", msg.Position)
	}
}

// MSG-15: メッセージが50件の会話では、50件と、残っていないことを返す。51件の会話では、新しい側の50件と、残っていることを返し、
// 続きは、最も古い1件と、残っていないことを返す。
func TestHistoryPages(t *testing.T) {
	s := openTestStore(t)
	a, b, pair := newPair(t)
	const limit = 50
	var conv domain.ConversationID
	for i := 1; i <= limit; i++ {
		sender := a
		if i%2 == 0 {
			sender = b
		}
		conv = mustSave(t, s, pair, newDraft(t, sender, "メッセージ")).Conversation
	}

	msgs, more, anchorFound := mustHistory(t, s, conv, nil, limit)
	wantPositions(t, msgs, 1, 50)
	if more || !anchorFound {
		t.Errorf("50件の会話の結果が違う: more=%v anchorFound=%v", more, anchorFound)
	}

	mustSave(t, s, pair, newDraft(t, a, "51件目"))
	msgs, more, anchorFound = mustHistory(t, s, conv, nil, limit)
	wantPositions(t, msgs, 2, 50)
	if !more || !anchorFound {
		t.Errorf("51件の会話の、最初の結果が違う: more=%v anchorFound=%v", more, anchorFound)
	}
	if msgs[49].Body.String() != "51件目" {
		t.Errorf("最新のメッセージが、末尾にない: %q", msgs[49].Body.String())
	}

	oldest := msgs[0].Position
	msgs, more, anchorFound = mustHistory(t, s, conv, &oldest, limit)
	wantPositions(t, msgs, 1, 1)
	if more || !anchorFound {
		t.Errorf("続きの結果が違う: more=%v anchorFound=%v", more, anchorFound)
	}

	// 起点より古いメッセージを、新しい側から、limit 件まで返す。
	before := domain.Position(40)
	msgs, more, anchorFound = mustHistory(t, s, conv, &before, 10)
	wantPositions(t, msgs, 30, 10)
	if !more || !anchorFound {
		t.Errorf("途中からの結果が違う: more=%v anchorFound=%v", more, anchorFound)
	}

	// 最も古いメッセージを起点にすると、何も返さず、残っていないことを返す。起点は、ある。
	first := domain.Position(1)
	msgs, more, anchorFound = mustHistory(t, s, conv, &first, limit)
	if len(msgs) != 0 || more || !anchorFound {
		t.Errorf("最も古いメッセージからの結果が違う: %d件 more=%v anchorFound=%v", len(msgs), more, anchorFound)
	}
}

// MSG-17: 起点の順序のメッセージが、その会話になければ、anchorFound を false にして、何も返さない。
func TestHistoryAnchorNotFound(t *testing.T) {
	s := openTestStore(t)
	a, _, pair := newPair(t)
	conv := mustSave(t, s, pair, newDraft(t, a, "1件目")).Conversation
	mustSave(t, s, pair, newDraft(t, a, "2件目"))
	// 別の会話には、3件目がある。
	_, _, other := newPair(t)
	for i := 0; i < 3; i++ {
		mustSave(t, s, other, newDraft(t, other.Low(), "別の会話"))
	}

	for _, position := range []domain.Position{3, 1 << 40} {
		msgs, more, anchorFound := mustHistory(t, s, conv, &position, 50)
		if len(msgs) != 0 || more || anchorFound {
			t.Errorf("起点 %d の結果が違う: %d件 more=%v anchorFound=%v", position, len(msgs), more, anchorFound)
		}
	}
}

// 表が、既にある保管先を、開き直せる。
func TestOpenWhenTablesExist(t *testing.T) {
	first := openTestStore(t)
	a, _, pair := newPair(t)
	saved := mustSave(t, first, pair, newDraft(t, a, "開き直す前"))

	second := openTestStore(t)
	msgs, _, _ := mustHistory(t, second, saved.Conversation, nil, 50)
	wantPositions(t, msgs, 1, 1)
}
