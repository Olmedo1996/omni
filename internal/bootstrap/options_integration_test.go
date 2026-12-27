//go:build integration

package bootstrap_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type optionsMsg struct {
	ID      string `json:"id"`
	Body    string `json:"body"`
	Options *struct {
		Items []struct {
			Key   string `json:"key"`
			Title string `json:"title"`
		} `json:"items"`
		ChosenKey *string `json:"chosen_key"`
	} `json:"options"`
	ChosenOption *struct {
		Key   string `json:"key"`
		Title string `json:"title"`
	} `json:"chosen_option"`
	ReplyTo *struct {
		MessageID *string `json:"message_id"`
	} `json:"reply_to"`
}

func optionsBody(clientID, text string, titles ...string) string {
	items := make([]map[string]string, len(titles))
	for i, t := range titles {
		items[i] = map[string]string{"title": t}
	}
	b, _ := json.Marshal(map[string]any{"kind": "message", "body": text, "client_message_id": clientID, "options": map[string]any{"items": items}})
	return string(b)
}

// Spec 0062 through the whole stack with a fake Telegram: options go as a keyboard, a tap
// comes back as the contact's answer with the option chosen (and the webhook answers the
// tap), a typed number counts too, and the limits are refused.
func TestOptions_Telegram(t *testing.T) {
	w := newTelegram(t)
	ana := telegramtest.From{ID: 4200000201, FirstName: "Ana"}
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "hola", nil), ""))
	w.settle()
	conv := w.conversation("4200000201")
	path := "/api/v1/conversations/" + conv + "/messages"

	m := testkit.Decode[optionsMsg](t, w.admin.Do(http.MethodPost, path, optionsBody("o-1", "¿Qué necesitas?", "Ventas", "Soporte", "Pagos")), http.StatusCreated)
	require.NotNil(t, m.Options)
	require.Len(t, m.Options.Items, 3)
	require.Equal(t, "3", m.Options.Items[2].Key)
	w.waitDelivery(m.ID, "sent")
	sent := w.tg.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, "¿Qué necesitas?", sent[0].Text)
	require.Len(t, sent[0].Keyboard, 3)
	require.Equal(t, "Pagos", sent[0].Keyboard[2].Text)

	// The tap: the webhook answers it, and Ana's answer quotes the options.
	h, ok := w.tg.Webhook(tgBot.ID)
	require.True(t, ok)
	u, err := url.Parse(h.URL)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, w.omni.URL+u.Path, bytes.NewReader(w.tg.Tap(ana, sent[0], sent[0].Keyboard[2].Data)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(telegram.HeaderSecret, h.Secret)
	res, err := w.omni.Client().Do(req)
	require.NoError(t, err)
	answer, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Contains(t, string(answer), `"method":"answerCallbackQuery"`)
	w.settle()

	list := func() []optionsMsg {
		t.Helper()
		return testkit.Decode[struct {
			Items []optionsMsg `json:"items"`
		}](t, w.admin.Do(http.MethodGet, path, ""), http.StatusOK).Items
	}
	find := func(id string) optionsMsg {
		t.Helper()
		for _, x := range list() {
			if x.ID == id {
				return x
			}
		}
		t.Fatalf("no message %s", id)
		return optionsMsg{}
	}
	var tap optionsMsg
	for _, x := range list() {
		if x.Body == "Pagos" {
			tap = x
		}
	}
	require.NotNil(t, tap.ChosenOption)
	require.Equal(t, "3", tap.ChosenOption.Key)
	require.NotNil(t, tap.ReplyTo)
	require.Equal(t, m.ID, *tap.ReplyTo.MessageID)
	require.Equal(t, "3", *find(m.ID).Options.ChosenKey)

	// Ana types "1": it counts for the last message with options.
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "1", nil), ""))
	w.settle()
	require.Equal(t, "1", *find(m.ID).Options.ChosenKey)

	// After a plain message from the team, a typed "2" is just text.
	w.waitDelivery(w.send(conv, "o-2", "Perfecto, te paso con ventas").ID, "sent")
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "2", nil), ""))
	w.settle()
	require.Equal(t, "1", *find(m.ID).Options.ChosenKey)

	// The limits, and what cannot go with options.
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, path, optionsBody("o-3", "x", "un título demasiado largo")).Code)
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, path, optionsBody("o-4", "x", "Sí", "si")).Code)
	note, _ := json.Marshal(map[string]any{"kind": "note", "body": "x", "client_message_id": "o-5", "options": map[string]any{"items": []map[string]string{{"title": "a"}}}})
	require.Equal(t, "options_not_allowed", testkit.Code(t, w.admin.Do(http.MethodPost, path, string(note)), http.StatusUnprocessableEntity))
}
