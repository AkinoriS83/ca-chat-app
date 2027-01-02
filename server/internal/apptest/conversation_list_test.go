package apptest

import (
	"crypto/sha256"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// listed は、会話の一覧の1件。
type listed struct {
	ConversationID string `json:"conversationId"`
	Partner        struct {
		ID          string  `json:"id"`
		Handle      *string `json:"handle"`
		DisplayName string  `json:"displayName"`
	} `json:"partner"`
	PartnerPresence *struct {
		Online   bool   `json:"online"`
		Revision uint64 `json:"revision"`
	} `json:"partnerPresence"`
	LastSentAt string `json:"lastSentAt"`
	Blocking   bool   `json:"blocking"`
}

// savePartner は、利用者を、保管の操作で、直接作る。登録の要求には、送信元ごとの上限があり(AUTH-13、AUTH-14)、
// 1つのテストで、多くの利用者を、要求では作れないためである。この利用者では、ログインできない。
func (e *env) savePartner(name string) user {
	e.t.Helper()
	u := user{handle: newHandle(e.t), name: name, contact: newContact(e.t)}
	handle, err := domain.NewHandle(u.handle)
	if err != nil {
		e.t.Fatal(err)
	}
	displayName, err := domain.NewDisplayName(u.name)
	if err != nil {
		e.t.Fatal(err)
	}
	contact, err := domain.NewContact(u.contact)
	if err != nil {
		e.t.Fatal(err)
	}
	token := domain.TokenHash(sha256.Sum256([]byte(randomHex(e.t, 32))))
	if err := e.store.SaveApplication(e.t.Context(), contact, token, time.Now().Add(time.Hour)); err != nil {
		e.t.Fatal(err)
	}
	result, err := e.store.CompleteRegistration(e.t.Context(), token, handle, displayName, domain.RestoreStoredSecret("ログインに使えない値"))
	if err != nil || result != outport.RegistrationCompleted {
		e.t.Fatalf("利用者を、作れない: %v %v", result, err)
	}
	saved, _, found, err := e.store.FindByContact(e.t.Context(), contact)
	if err != nil || !found {
		e.t.Fatalf("作った利用者が、居ない: %v", err)
	}
	u.id = string(saved.ID)
	return u
}

// saveMessage は、送信の日時を指定して、メッセージを、保管の操作で、直接保管し、会話の識別子を返す。
func (e *env) saveMessage(sender, partner user, sentAt time.Time) string {
	e.t.Helper()
	pair, err := domain.NewPair(domain.UserID(sender.id), domain.UserID(partner.id))
	if err != nil {
		e.t.Fatal(err)
	}
	sendID, err := domain.ParseSendID(newUUID(e.t))
	if err != nil {
		e.t.Fatal(err)
	}
	body, err := domain.NewBody("メッセージ")
	if err != nil {
		e.t.Fatal(err)
	}
	msg, created, err := e.store.Save(e.t.Context(), pair, domain.Draft{Sender: domain.UserID(sender.id), SendID: sendID, Body: body, SentAt: sentAt})
	if err != nil || !created {
		e.t.Fatalf("メッセージを、保管できない: %v %v", created, err)
	}
	return msg.Conversation.String()
}

// listAfter は、続きの位置を指定して、会話の一覧を求める。
func (e *env) listAfter(actor user, after string) response {
	e.t.Helper()
	return e.do("GET", "/api/conversation-list?after="+url.QueryEscape(after), actor, "")
}

// mustList は、一覧の応答が、成功であることを確かめて、会話と、続きの位置を返す。残っていない場合、位置は、空である。
func mustList(t *testing.T, resp response) (conversations []listed, next string) {
	t.Helper()
	if resp.status != http.StatusOK {
		t.Fatalf("一覧を、取得できない: %d %s", resp.status, resp.body)
	}
	var out struct {
		Conversations []listed `json:"conversations"`
		Next          *string  `json:"next"`
	}
	if err := json.Unmarshal([]byte(resp.body), &out); err != nil {
		t.Fatalf("応答を、読めない: %v: %s", err, resp.body)
	}
	if out.Next != nil {
		if *out.Next == "" {
			t.Fatal("続きの位置が、空である")
		}
		next = *out.Next
	}
	return out.Conversations, next
}

// listedJSON は、一覧の1件の、応答の形を返す。最後の送信の日時は、last のものである。
//
// 相手は、オフラインである。どの利用者も、配信の接続を、まだ1度も求めていない場合に使う(順を示す値が、始めの 0 である)。
func listedJSON(t *testing.T, partner user, last message) string {
	t.Helper()
	return `{"conversationId":"` + last.ConversationID + `","partner":` + partner.profile(t) + `,"partnerPresence":{"online":false,"revision":0},"lastSentAt":"` + last.SentAt + `","blocking":false}`
}

// wantConversations は、会話の識別子の並びを確かめる。
func wantConversations(t *testing.T, got []listed, want ...string) {
	t.Helper()
	ids := make([]string, len(got))
	for i, one := range got {
		ids[i] = one.ConversationID
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("会話の並びが違う:\n got  %v\n want %v", ids, want)
	}
}

// CNV-08、CNV-13、AUTH-43、AUTH-44: 成立している、自分の会話だけを示す。示すのは、相手の、その時点のプロフィールと、
// プレゼンス、最後の送信の日時であり、連絡先はない。相手は、ログインしただけでは、オンラインにならない(PRES-01)。
// 1件分の応答は、一覧の1件と、同じ内容である。
func TestConversationList(t *testing.T) {
	e := newChatEnv(t)
	const list = "/api/conversation-list"
	const empty = `{"conversations":[],"next":null}`
	// 会話のない利用者。会話を求めただけでは、成立せず、一覧に現れない。
	wantOK(t, e.do("GET", list, e.alice, ""), empty)
	e.findConversation(e.alice, e.bob.handle)
	wantOK(t, e.do("GET", list, e.alice, ""), empty)

	sent := e.mustSendTo(e.alice, e.bob, "alice から bob へ")
	others := e.mustSendTo(e.bob, e.carol, "alice の参加していない会話")
	wantBoth := func(actor, partner user, last message) {
		t.Helper()
		one := listedJSON(t, partner, last)
		wantOK(t, e.do("GET", list, actor, ""), `{"conversations":[`+one+`],"next":null}`)
		wantOK(t, e.do("GET", list+"/"+last.ConversationID, actor, ""), one)
	}
	wantBoth(e.alice, e.bob, sent)
	wantBoth(e.carol, e.bob, others)
	for _, one := range []struct {
		partner user
		last    message
	}{{e.alice, sent}, {e.carol, others}} {
		wantOK(t, e.do("GET", list+"/"+one.last.ConversationID, e.bob, ""), listedJSON(t, one.partner, one.last))
	}

	// 相手が、プロフィールを変え、返信した後は、その時点の値である。
	bob := e.bob
	bob.handle, bob.name = newHandle(t), "<i>新しい名前</i>"
	wantOK(t, e.edit(e.bob, bob.handle, bob.name), bob.profile(t))
	reply := e.mustSendIn(e.bob, sent.ConversationID, "返信")
	wantBoth(e.alice, bob, reply)

	// 作った値を、続きの位置に指定しても、自分の会話だけを示す。ほかの利用者の会話の識別子でも、当たらない識別子でも、同じである。
	for _, id := range []string{sent.ConversationID, others.ConversationID, newUUID(t)} {
		wantOK(t, e.listAfter(e.alice, "9999999999999999_"+id), `{"conversations":[`+listedJSON(t, bob, reply)+`],"next":null}`)
		wantOK(t, e.listAfter(e.alice, "0_"+id), empty)
	}
}

// CNV-08: 会話が50件の利用者には、50件と、残っていないことを、51件の利用者には、新しい側の50件と、残っていることを示し、
// 続きで、残りの1件と、残っていないことを示す。取得の間に、メッセージが保管された会話は、続きに現れない。
func TestConversationListPages(t *testing.T) {
	e := newEnv(t)
	alice := e.join("alice")
	base := time.Now().Add(-time.Hour)
	partners := map[string]user{}
	// want は、新しい順の、会話の識別子。
	var want []string
	add := func(i int) user {
		partner := e.savePartner("相手 " + strconv.Itoa(i))
		id := e.saveMessage(partner, alice, base.Add(-time.Duration(i)*time.Second))
		partners[id] = partner
		want = append(want, id)
		return partner
	}
	for i := range 50 {
		add(i)
	}
	first, next := mustList(t, e.do("GET", "/api/conversation-list", alice, ""))
	wantConversations(t, first, want...)
	if next != "" {
		t.Errorf("50件の利用者で、残っていることになっている: %s", next)
	}
	for _, one := range first {
		if p := partners[one.ConversationID]; one.Partner.ID != p.id || one.Partner.Handle == nil || *one.Partner.Handle != p.handle || one.Partner.DisplayName != p.name {
			t.Errorf("相手が違う: got %+v, want %s %s", one.Partner, p.id, p.handle)
		}
	}

	oldest := add(50)
	first, next = mustList(t, e.do("GET", "/api/conversation-list", alice, ""))
	wantConversations(t, first, want[:50]...)
	if next == "" {
		t.Fatal("51件の利用者で、残っていないことになっている")
	}
	rest, end := mustList(t, e.listAfter(alice, next))
	wantConversations(t, rest, want[50])
	if end != "" {
		t.Errorf("続きで、残っていることになっている: %s", end)
	}

	// 続きを取得する前に、残りの会話に、メッセージが保管された。続きには現れず、取得し直すと、先頭にある。
	e.mustSendTo(alice, oldest, "新しいメッセージ")
	wantOK(t, e.listAfter(alice, next), `{"conversations":[],"next":null}`)
	first, _ = mustList(t, e.do("GET", "/api/conversation-list", alice, ""))
	wantConversations(t, first, append([]string{want[50]}, want[:49]...)...)
}

// CNV-11: 続きの位置として読み取れない値を、入力が正しくないことを示して、拒否する。
func TestConversationListInvalidPosition(t *testing.T) {
	e := newEnv(t)
	alice := e.join("alice")
	id := newUUID(t)
	for name, after := range map[string]string{
		"空": "", "区切りがない": "1" + id, "数字が、0桁": "_" + id, "数字が、17桁": strings.Repeat("1", 17) + "_" + id,
		"数字でない": "1a_" + id, "負の数": "-1_" + id, "識別子がない": "1_", "識別子の形式が、正しくない": "1_x",
		"識別子が、大文字": "1_" + strings.ToUpper("a"+id[1:]), "前後の空白": " 1_" + id + " ", "U+0000": "1_" + id + "\x00",
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.listAfter(alice, after), http.StatusBadRequest, "invalid_input")
		})
	}
	// 16桁までは、読み取れる。
	wantOK(t, e.listAfter(alice, strings.Repeat("9", 16)+"_"+id), `{"conversations":[],"next":null}`)
}
