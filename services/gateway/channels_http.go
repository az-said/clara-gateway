package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
	"github.com/az-said/clara-gateway/internal/region"
	"github.com/az-said/clara-gateway/services/gateway/channels/whatsapp"
)

func (s *Server) whatsappVerify(w http.ResponseWriter, r *http.Request) {
	if s.WA == nil {
		http.Error(w, "whatsapp disabled", 404)
		return
	}
	if r.URL.Query().Get("hub.mode") == "subscribe" && r.URL.Query().Get("hub.verify_token") == s.WA.VerifyToken {
		_, _ = io.WriteString(w, r.URL.Query().Get("hub.challenge"))
		return
	}
	http.Error(w, "forbidden", 403)
}

func (s *Server) whatsappInbound(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	from, text, ok := whatsapp.ParseInbound(b)
	if !ok {
		w.WriteHeader(200)
		return
	}
	emp, enrolled := s.Registry.Lookup("whatsapp", from)
	if !enrolled {
		http.Error(w, "unknown sender", 401)
		return
	}
	s.intake(r, emp, text, routerv1.Channel_CHANNEL_WHATSAPP)
	if s.WA != nil && text != "" {
		_ = s.WA.Send(r.Context(), from, "Clara accepted your task.")
	}
	w.WriteHeader(200)
}

func (s *Server) imessageInbound(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	from, text := parseBBWebhook(b)
	if from == "" {
		w.WriteHeader(200)
		return
	}
	emp, enrolled := s.Registry.Lookup("imessage", from)
	if !enrolled {
		http.Error(w, "unknown sender", 401)
		return
	}
	s.intake(r, emp, text, routerv1.Channel_CHANNEL_IMESSAGE)
	w.WriteHeader(200)
}

func (s *Server) intake(r *http.Request, employeeID, text string, ch routerv1.Channel) {
	if s.Router == nil || strings.TrimSpace(text) == "" {
		return
	}
	_, _ = s.Router.CreateTask(r.Context(), &routerv1.CreateTaskRequest{
		Employee: &commonv1.EmployeeRef{
			Tenant:     &commonv1.TenantRef{TenantId: "dev", Region: region.Deploy()},
			EmployeeId: employeeID,
		},
		Channel:         ch,
		ChannelIdentity: employeeID,
		Text:            text,
	})
}

func parseBBWebhook(b []byte) (from, text string) {
	// BlueBubbles webhook: {data:{guid, handle:{address}, text}} or {message, address}
	type wrap struct {
		Data struct {
			Text   string `json:"text"`
			Handle struct {
				Address string `json:"address"`
			} `json:"handle"`
			Chats []struct {
				ChatIdentifier string `json:"chatIdentifier"`
			} `json:"chats"`
		} `json:"data"`
		Message string `json:"message"`
		Address string `json:"address"`
	}
	var w wrap
	if err := json.Unmarshal(b, &w); err != nil {
		return "", ""
	}
	text = w.Data.Text
	if text == "" {
		text = w.Message
	}
	from = w.Data.Handle.Address
	if from == "" && len(w.Data.Chats) > 0 {
		from = w.Data.Chats[0].ChatIdentifier
	}
	if from == "" {
		from = w.Address
	}
	return from, text
}
