package telegram_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

var bot = telegramtest.Bot{ID: 7000000001, Token: telegramtest.Token(7000000001, "AAHdevfaketelegramsecret000000001"),
	Username: "omni_dev_bot", FirstName: "Omni Dev"}

func setup(t *testing.T) (*telegramtest.Telegram, telegram.Provider) {
	t.Helper()
	fake := telegramtest.New(bot)
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return fake, telegram.Provider{API: telegram.NewClient(srv.URL)}
}

func account(t *testing.T, p telegram.Provider, token string) integrations.Account {
	t.Helper()
	a, err := p.Normalize(nil, map[string]string{telegram.FieldBotToken: token})
	require.NoError(t, err)
	return a
}

func TestNormalize_TheBotIDIsTheAccountAndEachCallMakesANewSecret(t *testing.T) {
	p := telegram.Provider{}
	a := account(t, p, " "+bot.Token+" ")
	require.Equal(t, "7000000001", a.ExternalID)
	require.Equal(t, bot.Token, a.Credentials[telegram.FieldBotToken])
	secret := a.Credentials[telegram.CredWebhookSecret]
	require.Regexp(t, `^[A-Za-z0-9_-]{43}$`, secret)
	require.NotEqual(t, secret, account(t, p, bot.Token).Credentials[telegram.CredWebhookSecret])

	fixed := telegram.Provider{Random: bytes.NewReader(make([]byte, 32))}
	require.Equal(t, strings.Repeat("A", 43), account(t, fixed, bot.Token).Credentials[telegram.CredWebhookSecret])

	for _, bad := range []string{"", "7000000001", "abc:AAHdevfaketelegramsecret000000001", "7000000001:short",
		"7000000001:AAH dev fake telegram secret 0000001", "7000000001:AAHdevfaketelegramsecret000000001/x"} {
		_, err := p.Normalize(nil, map[string]string{telegram.FieldBotToken: bad})
		var ve *integrations.ValidationError
		require.ErrorAs(t, err, &ve, bad)
		require.Equal(t, "credentials.bot_token", ve.Fields[0].Field)
	}
}

func TestDescribe_ChecksTheBotAndShowsItsUsername(t *testing.T) {
	fake, p := setup(t)
	ctx := context.Background()
	got, err := p.Describe(ctx, account(t, p, bot.Token))
	require.NoError(t, err)
	require.Equal(t, map[string]string{telegram.ConfigBotUsername: "omni_dev_bot", telegram.ConfigBotName: "Omni Dev"}, got)

	// A token Telegram does not know, or one revoked in BotFather, is rejected.
	_, err = p.Describe(ctx, account(t, p, telegramtest.Token(7000000002, "AAHdevfaketelegramsecret000000002")))
	require.ErrorIs(t, err, integrations.ErrRejected)
	fake.Revoke(bot.Token, true)
	require.ErrorIs(t, p.Verify(ctx, account(t, p, bot.Token)), integrations.ErrRejected)

	// Telegram unreachable is not a rejection.
	down := telegram.Provider{API: telegram.NewClient("http://127.0.0.1:1")}
	require.ErrorIs(t, down.Verify(ctx, account(t, down, bot.Token)), integrations.ErrUnavailable)
}

func TestDescribe_RefusesATokenOfAnotherBot(t *testing.T) {
	// The fake answers getMe for this token with bot 7000000001, but the token says 7000000009.
	other := telegramtest.Bot{ID: 7000000001, Token: telegramtest.Token(7000000009, "AAHdevfaketelegramsecret000000009")}
	srv := httptest.NewServer(telegramtest.New(other))
	defer srv.Close()
	p := telegram.Provider{API: telegram.NewClient(srv.URL)}
	_, err := p.Describe(context.Background(), account(t, p, other.Token))
	require.ErrorIs(t, err, integrations.ErrRejected)
}

func TestRegisterWebhook_AsksOnlyForMessagesWithTheSecret(t *testing.T) {
	fake, p := setup(t)
	ctx := context.Background()
	a := account(t, p, bot.Token)
	require.NoError(t, p.RegisterWebhook(ctx, a, "https://omni.example/webhooks/telegram/tok"))
	h, ok := fake.Webhook(bot.ID)
	require.True(t, ok)
	require.Equal(t, telegramtest.Webhook{URL: "https://omni.example/webhooks/telegram/tok",
		Secret: a.Credentials[telegram.CredWebhookSecret], AllowedUpdates: []string{"message", "message_reaction"}}, h)

	fake.RefuseWebhooks(true)
	var rej *integrations.RejectedError
	require.ErrorAs(t, p.RegisterWebhook(ctx, a, "https://omni.example/x"), &rej)
	require.Equal(t, integrations.WebhookURLRejected, rej.Code)

	fake.RefuseWebhooks(false)
	fake.Revoke(bot.Token, true)
	require.ErrorIs(t, p.RegisterWebhook(ctx, a, "https://omni.example/x"), integrations.ErrRejected)

	// A secret that is not one omni made never reaches Telegram.
	a.Credentials[telegram.CredWebhookSecret] = "bad secret"
	require.ErrorIs(t, p.RegisterWebhook(ctx, a, "https://omni.example/x"), integrations.ErrUnavailable)
}

func TestReceive_OnlyTheRightSecretPasses(t *testing.T) {
	creds := map[string]string{telegram.CredWebhookSecret: "s3cret_value"}
	body := telegramtest.Update(10, telegramtest.From{ID: 42, FirstName: "Ana"}, 5, "Hola", time.Unix(1_765_000_000, 0), nil)
	for _, h := range []string{"", "s3cret_valuE", "s3cret_value "} {
		header := http.Header{}
		if h != "" {
			header.Set(telegram.HeaderSecret, h)
		}
		_, err := telegram.Adapter{}.Receive(creds, header, body, time.Now())
		require.ErrorIs(t, err, channels.ErrUnauthorized, h)
	}
	// No secret stored: nothing passes, not even an empty header.
	_, err := telegram.Adapter{}.Receive(map[string]string{}, http.Header{}, body, time.Now())
	require.ErrorIs(t, err, channels.ErrUnauthorized)

	header := http.Header{}
	header.Set(telegram.HeaderSecret, "s3cret_value")
	evs, err := telegram.Adapter{}.Receive(creds, header, body, time.Now())
	require.NoError(t, err)
	require.Equal(t, []channels.InboundEvent{{
		EventID: "42:5", Kind: channels.KindMessage, ContactRef: "42", ContactName: "Ana", MessageID: "42:5",
		Text: "Hola", ContentType: channels.ContentText, OccurredAt: time.Unix(1_765_000_000, 0).UTC(),
	}}, evs)
}

func TestParse_MapsEachKindOfContent(t *testing.T) {
	from := telegramtest.From{ID: 42, FirstName: "Ana", LastName: "Paz"}
	cases := []struct {
		name, text, wantType, wantText string
		extra                          map[string]any
	}{
		{"text", "Hola", channels.ContentText, "Hola", nil},
		{"photo", "", channels.ContentImage, "mira", map[string]any{"photo": []any{map[string]any{"file_id": "a"}}, "caption": "mira"}},
		{"video", "", channels.ContentVideo, "", map[string]any{"video": map[string]any{"file_id": "a"}}},
		{"video note", "", channels.ContentVideo, "", map[string]any{"video_note": map[string]any{"file_id": "a"}}},
		{"animation", "", channels.ContentVideo, "", map[string]any{"animation": map[string]any{"file_id": "a"}, "document": map[string]any{"file_id": "a", "file_name": "x.gif"}}},
		{"voice", "", channels.ContentAudio, "", map[string]any{"voice": map[string]any{"file_id": "a"}}},
		{"audio", "", channels.ContentAudio, "", map[string]any{"audio": map[string]any{"file_id": "a", "performer": "Soda Stereo", "title": "De música ligera"}}},
		{"document", "", channels.ContentDocument, "", map[string]any{"document": map[string]any{"file_id": "a", "file_name": "factura.pdf"}}},
		{"sticker", "", channels.ContentSticker, "😀", map[string]any{"sticker": map[string]any{"emoji": "😀"}}},
		{"location", "", channels.ContentLocation, "-34.603722,-58.381592", map[string]any{"location": map[string]any{"latitude": -34.603722, "longitude": -58.381592}}},
		{"venue", "", channels.ContentLocation, "Obelisco, Av. 9 de Julio", map[string]any{"location": map[string]any{"latitude": 1, "longitude": 1}, "venue": map[string]any{"title": "Obelisco", "address": "Av. 9 de Julio"}}},
		{"contact", "", channels.ContentContacts, "Beto Gil", map[string]any{"contact": map[string]any{"first_name": "Beto", "last_name": "Gil", "phone_number": "+5491100000000"}}},
		{"poll", "", channels.ContentUnsupported, "", map[string]any{"poll": map[string]any{"id": "1"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			evs, err := telegram.Parse(telegramtest.Update(1, from, 9, c.text, time.Unix(1_765_000_000, 0), c.extra))
			require.NoError(t, err)
			require.Len(t, evs, 1)
			require.Equal(t, c.wantType, evs[0].ContentType)
			require.Equal(t, c.wantText, evs[0].Text)
			require.Equal(t, "Ana Paz", evs[0].ContactName)
			require.Empty(t, evs[0].ContactPhone, "a shared contact's phone is never the sender's")
		})
	}
}

func TestParse_ReadsFilesAndPlaces(t *testing.T) {
	from := telegramtest.From{ID: 42, FirstName: "Ana"}
	parse := func(extra map[string]any) channels.InboundEvent {
		t.Helper()
		evs, err := telegram.Parse(telegramtest.Update(1, from, 9, "", time.Unix(1_765_000_000, 0), extra))
		require.NoError(t, err)
		require.Len(t, evs, 1)
		return evs[0]
	}

	photo := parse(map[string]any{"photo": []any{
		map[string]any{"file_id": "small", "width": 90, "height": 60, "file_size": 1000},
		map[string]any{"file_id": "big", "width": 1280, "height": 853, "file_size": 90000},
		map[string]any{"file_id": "mid", "width": 320, "height": 213, "file_size": 9000},
	}})
	require.Equal(t, []channels.InboundMedia{{Ref: "big", MimeType: "image/jpeg", Size: 90000, Class: "image"}}, photo.Media,
		"the largest size, which Telegram encodes as JPEG")

	doc := parse(map[string]any{"document": map[string]any{
		"file_id": "d1", "file_name": "factura.pdf", "mime_type": "application/pdf", "file_size": 2048,
	}, "caption": "la de marzo"})
	require.Equal(t, "la de marzo", doc.Text)
	require.Equal(t, []channels.InboundMedia{{Ref: "d1", Filename: "factura.pdf", MimeType: "application/pdf", Size: 2048, Class: "document"}}, doc.Media)

	voice := parse(map[string]any{"voice": map[string]any{"file_id": "v1", "mime_type": "audio/ogg"}})
	require.Equal(t, "voice", voice.Media[0].Class)

	anim := parse(map[string]any{"animation": map[string]any{"file_id": "g1"}, "document": map[string]any{"file_id": "g1"}})
	require.Len(t, anim.Media, 1, "an animation is one file, not also a document")
	require.Equal(t, "animation", anim.Media[0].Class)

	sticker := parse(map[string]any{"sticker": map[string]any{"file_id": "s1", "emoji": "x"}})
	require.Equal(t, "x", sticker.Text)
	require.Equal(t, "s1", sticker.Media[0].Ref)

	venue := parse(map[string]any{
		"location": map[string]any{"latitude": -34.6, "longitude": -58.38},
		"venue": map[string]any{"title": "Obelisco", "address": "Av. 9 de Julio",
			"location": map[string]any{"latitude": -34.6, "longitude": -58.38}},
	})
	require.Equal(t, &channels.InboundLocation{Latitude: -34.6, Longitude: -58.38, Name: "Obelisco", Address: "Av. 9 de Julio"}, venue.Location)

	pin := parse(map[string]any{"location": map[string]any{"latitude": -34.6, "longitude": -58.38}})
	require.Equal(t, &channels.InboundLocation{Latitude: -34.6, Longitude: -58.38}, pin.Location)

	far := parse(map[string]any{"location": map[string]any{"latitude": 95, "longitude": 0}})
	require.Nil(t, far.Location, "coordinates out of range keep only the text")
	require.Equal(t, channels.ContentLocation, far.ContentType)
}

func TestParse_DropsWhatIsNotAPrivateMessageFromAPerson(t *testing.T) {
	at := time.Unix(1_765_000_000, 0)
	private := func(mut func(m map[string]any)) []byte {
		m := map[string]any{"message_id": 3, "date": at.Unix(), "text": "x",
			"from": map[string]any{"id": 42, "is_bot": false, "first_name": "A"},
			"chat": map[string]any{"id": 42, "type": "private"}}
		mut(m)
		b, _ := jsonMarshal(map[string]any{"update_id": 1, "message": m})
		return b
	}
	for name, body := range map[string][]byte{
		"group":        private(func(m map[string]any) { m["chat"] = map[string]any{"id": -100, "type": "group"} }),
		"supergroup":   private(func(m map[string]any) { m["chat"] = map[string]any{"id": -100, "type": "supergroup"} }),
		"from a bot":   private(func(m map[string]any) { m["from"] = map[string]any{"id": 9, "is_bot": true, "first_name": "B"} }),
		"no sender":    private(func(m map[string]any) { delete(m, "from") }),
		"message id 0": private(func(m map[string]any) { m["message_id"] = 0 }),
		"edited":       []byte(`{"update_id":2,"edited_message":{"message_id":3,"date":1,"chat":{"id":42,"type":"private"},"text":"y"}}`),
	} {
		evs, err := telegram.Parse(body)
		require.NoError(t, err, name)
		require.Empty(t, evs, name)
	}
	for _, bad := range []string{``, `[]`, `{"update_id":0}`, `{"update_id":"x"}`} {
		_, err := telegram.Parse([]byte(bad))
		require.ErrorIs(t, err, channels.ErrMalformed, bad)
	}
}

func TestParse_UsesTheUsernameWhenThereIsNoName(t *testing.T) {
	evs, err := telegram.Parse(telegramtest.Update(1, telegramtest.From{ID: 42, Username: "ana_p"}, 1, "hola", time.Now(), nil))
	require.NoError(t, err)
	require.Equal(t, "@ana_p", evs[0].ContactName)
}

func sender(t *testing.T) (*telegramtest.Telegram, telegram.Sender) {
	fake, p := setup(t)
	return fake, telegram.Sender{API: p.API, Token: bot.Token}
}

func TestSendText_PlainTextWithoutPreview(t *testing.T) {
	fake, s := sender(t)
	id, err := s.SendText(context.Background(), "42", "Hola *Ana* https://example.com")
	require.NoError(t, err)
	require.Equal(t, "42:1", id)
	require.Equal(t, []telegramtest.Sent{{BotID: bot.ID, ChatID: 42, MessageID: 1, Text: "Hola *Ana* https://example.com", Method: "sendMessage"}}, fake.Sent())
}

// Spec 0039: a reply written with format goes with parse_mode HTML.
func TestSendText_HTMLWhenAsked(t *testing.T) {
	fake, s := sender(t)
	s.HTML = true
	_, err := s.SendText(context.Background(), "42", "<b>Hola</b> &amp; adiós")
	require.NoError(t, err)
	require.Equal(t, []telegramtest.Sent{{BotID: bot.ID, ChatID: 42, MessageID: 1, Text: "<b>Hola</b> &amp; adiós", ParseMode: "HTML", Method: "sendMessage"}}, fake.Sent())
}

func TestSendText_ClassifiesFailures(t *testing.T) {
	fake, s := sender(t)
	ctx := context.Background()

	_, err := s.SendText(ctx, "abc", "hola")
	require.ErrorIs(t, err, telegram.ErrBadRecipient)
	_, err = s.SendText(ctx, "42", "  ")
	require.ErrorIs(t, err, telegram.ErrBadText)
	_, err = s.SendText(ctx, "42", strings.Repeat("😀", telegram.MaxTextLen/2+1)) // 4098 UTF-16 units
	require.ErrorIs(t, err, telegram.ErrBadText)
	require.Zero(t, fake.SendAttempts(), "nothing invalid reaches Telegram")

	check := func(want telegram.Class, code string) {
		t.Helper()
		_, err := s.SendText(ctx, "42", "hola")
		e, ok := telegram.AsError(err)
		require.True(t, ok, err)
		require.Equal(t, want, e.Class)
		require.Equal(t, code, e.Code)
	}
	fake.Block(42, true)
	check(telegram.ClassPermanent, telegram.FailureBlocked)
	fake.Block(42, false)
	fake.FailSends(1)
	check(telegram.ClassRetry, "")
	fake.Revoke(bot.Token, true)
	check(telegram.ClassToken, telegram.FailureCredentials)
	fake.Revoke(bot.Token, false)

	_, err = s.SendText(ctx, "-1", "hola")
	e, _ := telegram.AsError(err)
	require.Equal(t, telegram.FailureChatNotFound, e.Code)
}

func TestSendText_RetryAfterAndUnknownOutcomes(t *testing.T) {
	ctx := context.Background()
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 7","parameters":{"retry_after":7}}`))
	}))
	defer limited.Close()
	_, err := telegram.Sender{API: telegram.NewClient(limited.URL), Token: bot.Token}.SendText(ctx, "42", "hola")
	e, _ := telegram.AsError(err)
	require.Equal(t, telegram.ClassRetry, e.Class)
	require.Equal(t, 7*time.Second, e.RetryAfter)

	// 2xx without a message id: Telegram may have sent it.
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer empty.Close()
	_, err = telegram.Sender{API: telegram.NewClient(empty.URL), Token: bot.Token}.SendText(ctx, "42", "hola")
	e, _ = telegram.AsError(err)
	require.Equal(t, telegram.ClassUnknown, e.Class)

	// The request was written and no answer came: unknown, never retried blindly.
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer slow.Close()
	defer close(release)
	c := telegram.NewClient(slow.URL)
	c.HTTP.Timeout = 200 * time.Millisecond
	_, err = telegram.Sender{API: c, Token: bot.Token}.SendText(ctx, "42", "hola")
	e, _ = telegram.AsError(err)
	require.Equal(t, telegram.ClassUnknown, e.Class)
}

func TestErrors_NeverCarryTheToken(t *testing.T) {
	ctx := context.Background()
	for _, base := range []string{"http://127.0.0.1:1", "http://[::1"} {
		_, err := telegram.Sender{API: telegram.NewClient(base), Token: bot.Token}.SendText(ctx, "42", "hola")
		require.Error(t, err)
		require.NotContains(t, err.Error(), bot.Token)
		require.NotContains(t, err.Error(), "AAHdev")
		var ue interface{ Unwrap() error }
		require.False(t, errors.As(err, &ue), "no wrapped transport error with the URL")
	}
}
