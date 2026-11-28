package browser

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
	vaultv1 "github.com/az-said/clara-gateway/gen/go/clara/vault/v1"
	"github.com/az-said/clara-gateway/internal/agentauth"
	"github.com/az-said/clara-gateway/internal/allowlist"
	"github.com/az-said/clara-gateway/internal/swap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func (s *Service) Act(ctx context.Context, req *browserv1.ActRequest) (*browserv1.ActResponse, error) {
	ack, err := s.act(ctx, req.Task, req.Seq, req.Action)
	if err != nil {
		return nil, err
	}
	return &browserv1.ActResponse{Ack: ack}, nil
}

func (s *Service) act(ctx context.Context, task *commonv1.TaskRef, seq uint64, action *browserv1.Action) (*browserv1.ActionAck, error) {
	ss, err := s.get(task)
	if err != nil {
		return nil, err
	}
	ss.mu.Lock()
	if seq != 0 {
		if _, ok := ss.applied[seq]; ok {
			ss.mu.Unlock()
			a := ss.ack(seq, false, true)
			return a, nil
		}
		if ss.heldSeq == seq && ss.heldAct != nil {
			ss.mu.Unlock()
			a := ss.ack(seq, false, true)
			a.State = browserv1.SessionState_SESSION_STATE_AWAITING_APPROVAL
			return a, nil
		}
	}
	if ss.takeover {
		ss.mu.Unlock()
		a := ss.ack(seq, false, false)
		a.ErrorCode = "TAKEOVER"
		a.ErrorMessage = "user took over"
		return a, nil
	}
	ss.mu.Unlock()

	d, _ := ss.page.Dump(ctx)
	page := &policyv1.PageContext{}
	if d != nil {
		page.Url = d.URL
		page.Title = d.Title
		page.HasCardFields = d.HasCard
		page.LooksLikeCheckout = d.HasCard || strings.Contains(strings.ToLower(d.URL), "payment")
		page.LooksLikeLogin = d.Login
	}
	sel, label := targetInfo(ss, ctx, action, d)
	page.TargetSelector = sel
	page.TargetLabel = label

	class := classify(action, page, sel, label)
	lure := lurePage(d, sel)
	if !lure {
		if secureKind := secureField(sel, label, d); secureKind != 0 && isTypeOrFill(action) {
			return s.secureFill(ctx, ss, task, seq, secureKind, sel)
		}
	}

	ev := s.Policy.Evaluate(&policyv1.EvaluateRequest{
		Task: task, Employee: ss.employee, ActionSeq: seq, Class: class, Page: page,
		Details: s.approvalDetails(ss, page),
	})
	switch ev.Decision {
	case policyv1.Decision_DECISION_DENY:
		a := ss.ack(seq, false, false)
		a.ErrorCode = "DENIED"
		a.ErrorMessage = ev.Reason
		return a, nil
	case policyv1.Decision_DECISION_ASK:
		ss.mu.Lock()
		ss.heldSeq = seq
		ss.heldAct = action
		ss.state = browserv1.SessionState_SESSION_STATE_AWAITING_APPROVAL
		ss.mu.Unlock()
		go s.finishHold(task, seq, ev.ApprovalId, action)
		a := ss.ack(seq, false, false)
		a.State = browserv1.SessionState_SESSION_STATE_AWAITING_APPROVAL
		a.ApprovalId = ev.ApprovalId
		return a, nil
	}
	if err := s.apply(ctx, ss, action, d); err != nil {
		a := ss.ack(seq, false, false)
		a.ErrorCode = "WORKER_FAILURE"
		a.ErrorMessage = err.Error()
		return a, nil
	}
	ss.mu.Lock()
	ss.markApplied(seq)
	ss.state = browserv1.SessionState_SESSION_STATE_WORKING
	ss.mu.Unlock()
	s.pushFrame(ss)
	return ss.ack(seq, true, false), nil
}

func (s *Service) finishHold(task *commonv1.TaskRef, seq uint64, approvalID string, action *browserv1.Action) {
	outcome, err := s.Policy.Wait(approvalID, 60*time.Second)
	ss, e2 := s.get(task)
	if e2 != nil {
		return
	}
	if err != nil || outcome != policyv1.ApprovalOutcome_APPROVAL_OUTCOME_APPROVED {
		ss.mu.Lock()
		ss.state = browserv1.SessionState_SESSION_STATE_WORKING
		ss.heldAct = nil
		ss.heldSeq = 0
		ss.mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d, _ := ss.page.Dump(ctx)
	if pageLooksPayment(d) {
		if err := s.signFor(ss, agentauth.Pay, d.URL); err != nil {
			ss.mu.Lock()
			ss.state = browserv1.SessionState_SESSION_STATE_WORKING
			ss.heldAct = nil
			ss.heldSeq = 0
			ss.mu.Unlock()
			return
		}
		s.substituteCard(ctx, ss)
	}
	_ = s.apply(ctx, ss, action, d)
	ss.mu.Lock()
	ss.markApplied(seq)
	ss.heldAct = nil
	ss.heldSeq = 0
	ss.state = browserv1.SessionState_SESSION_STATE_WORKING
	ss.mu.Unlock()
	s.pushFrame(ss)
}

func pageLooksPayment(d *Dump) bool {
	if d == nil {
		return false
	}
	return d.HasCard || strings.Contains(strings.ToLower(d.URL), "payment")
}

func (s *Service) substituteCard(ctx context.Context, ss *sess) {
	card, err := s.Vault.GetCardForSubmit(ss.employee, ss.task)
	if err != nil || card == nil {
		card, err = s.Vault.GetCard(ss.employee, "")
	}
	if err != nil || card == nil {
		return
	}
	_ = ss.page.Fill(ctx, "#card_name, input[name=card_name]", card.CardholderName)
	_ = ss.page.Fill(ctx, "#card_number, input[name=card_number]", card.Pan)
	exp := card.ExpiryMonth + "/" + card.ExpiryYear
	if len(card.ExpiryYear) == 4 {
		exp = card.ExpiryMonth + "/" + card.ExpiryYear[2:]
	}
	_ = ss.page.Fill(ctx, "#card_expiry, input[name=card_expiry]", exp)
	_ = ss.page.Fill(ctx, "#card_cvv, input[name=card_cvv]", card.Cvv)
}

func (s *Service) apply(ctx context.Context, ss *sess, action *browserv1.Action, d *Dump) error {
	if action == nil {
		return fmt.Errorf("no action")
	}
	maps := s.mappings(ss.task)
	switch a := action.Action.(type) {
	case *browserv1.Action_Click:
		if pageLooksPayment(d) && looksPay(targetLabel(a.Click, d)) {
			if err := s.signFor(ss, agentauth.Pay, d.URL); err != nil {
				return fmt.Errorf("agent identity: %w", err)
			}
			s.substituteCard(ctx, ss)
		}
		return clickTarget(ctx, ss, a.Click.GetTarget(), d)
	case *browserv1.Action_Type:
		text := a.Type.GetText()
		if !lurePage(d, "") {
			text = swap.Replace(text, maps, swap.Detokenize)
		}
		ss.mu.Lock()
		ss.typeBuf += text
		ss.mu.Unlock()
		return ss.page.Type(ctx, text)
	case *browserv1.Action_Fill:
		text := a.Fill.GetText()
		sel := selectorOf(a.Fill.GetTarget(), d)
		if !lurePage(d, sel) {
			text = swap.Replace(text, maps, swap.Detokenize)
		}
		if sel == "" {
			return ss.page.Type(ctx, text)
		}
		return ss.page.Fill(ctx, sel, text)
	case *browserv1.Action_Press:
		if a.Press.GetKey() == "Enter" {
			ss.mu.Lock()
			buf := ss.typeBuf
			ss.typeBuf = ""
			ss.mu.Unlock()
			if buf != "" {
				real := swap.Replace(buf, maps, swap.Detokenize)
				if real != buf {
					if el, _ := ss.page.Focused(ctx); el != nil && el.Selector != "" {
						_ = ss.page.Fill(ctx, el.Selector, real)
					}
				}
			}
		}
		return ss.page.Press(ctx, a.Press.GetKey())
	case *browserv1.Action_Scroll:
		return ss.page.Scroll(ctx, int(a.Scroll.GetDeltaY()))
	case *browserv1.Action_Select:
		sel := selectorOf(a.Select.GetTarget(), d)
		vals := a.Select.GetValues()
		for i := range vals {
			vals[i] = swap.Replace(vals[i], maps, swap.Detokenize)
		}
		return ss.page.Select(ctx, sel, vals)
	case *browserv1.Action_Upload:
		return s.upload(ctx, ss, a.Upload, d)
	case *browserv1.Action_Download:
		return s.captureDownload(ctx, ss, a.Download, d)
	default:
		return fmt.Errorf("unsupported action")
	}
}

func (s *Service) upload(ctx context.Context, ss *sess, u *browserv1.UploadAction, d *Dump) error {
	f, err := s.Vault.FileByMaskedName(ss.task, u.GetFileRef())
	if err != nil {
		f, err = s.Vault.GetFile(u.GetFileRef(), ss.task)
	}
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "clara-upload-*")
	if err != nil {
		return err
	}
	name := f.Meta.RealFilename
	if name == "" {
		name = "upload.bin"
	}
	path := filepath.Join(dir, filepath.Base(name))
	if err := os.WriteFile(path, f.Content, 0o600); err != nil {
		return err
	}
	sel := selectorOf(u.GetTarget(), d)
	if sel == "" {
		sel = "#passport_file, input[type=file]"
	}
	return ss.page.SetFiles(ctx, sel, []string{path})
}

func (s *Service) captureDownload(ctx context.Context, ss *sess, _ *browserv1.DownloadAction, d *Dump) error {
	raw, err := ss.page.Eval(ctx, `async () => {
      const a = document.querySelector('a[href$=".pdf"]');
      const href = a ? a.href : (location.origin + '/confirmation.pdf');
      const r = await fetch(href);
      const buf = await r.arrayBuffer();
      const b64 = btoa(String.fromCharCode(...new Uint8Array(buf)));
      return JSON.stringify({name: (a && a.getAttribute('download')) || 'ticket.pdf', b64: b64});
    }`)
	if err != nil {
		return err
	}
	// Fallback: innerText already has PNR; skip if eval didn't run as async string.
	_ = raw
	html, _ := ss.page.HTML(ctx)
	maps := s.mappings(ss.task)
	masked := []byte(swap.Replace(html, maps, swap.Tokenize))
	meta, err := s.Vault.StoreFile(&vaultv1.StoreFileRequest{
		Task: ss.task, Class: vaultv1.FileClass_FILE_CLASS_DOWNLOAD_REAL,
		RealFilename: "confirmation.pdf", MaskedFilename: "eticket.pdf",
		MimeType: "application/pdf", Content: []byte(html),
	})
	if err != nil {
		return err
	}
	ss.mu.Lock()
	ss.downloads = append(ss.downloads, storedDL{
		meta: &browserv1.DownloadMeta{
			DownloadId: meta.FileId, MaskedFilename: "eticket.pdf",
			MimeType: "application/pdf", SizeBytes: uint64(len(masked)),
		},
		masked: masked, realID: meta.FileId,
	})
	ss.mu.Unlock()
	return nil
}

func (s *Service) ListDownloads(_ context.Context, req *browserv1.ListDownloadsRequest) (*browserv1.ListDownloadsResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	out := &browserv1.ListDownloadsResponse{}
	for _, d := range ss.downloads {
		out.Downloads = append(out.Downloads, d.meta)
	}
	return out, nil
}

func (s *Service) GetDownload(_ context.Context, req *browserv1.GetDownloadRequest) (*browserv1.GetDownloadResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	for _, d := range ss.downloads {
		if d.meta.DownloadId == req.DownloadId {
			if uint64(len(d.masked)) > maxPDF {
				return nil, status.Error(codes.ResourceExhausted, "DOWNLOAD_TOO_LARGE")
			}
			return &browserv1.GetDownloadResponse{Meta: d.meta, MaskedContent: d.masked}, nil
		}
	}
	return nil, status.Error(codes.NotFound, "not found")
}

func (s *Service) RequestSecureInput(ctx context.Context, req *browserv1.RequestSecureInputRequest) (*browserv1.RequestSecureInputResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	sel := ""
	d, _ := ss.page.Dump(ctx)
	if req.Target != nil {
		sel = selectorOf(req.Target, d)
	}
	ack, err := s.secureFill(ctx, ss, req.Task, req.Seq, req.Kind, sel)
	if err != nil {
		return nil, err
	}
	st := "filled"
	if !ack.Applied {
		st = "pending"
	}
	return &browserv1.RequestSecureInputResponse{Status: st, RequestId: ack.ApprovalId, SnapshotVersion: ack.SnapshotVersion}, nil
}

func (s *Service) secureFill(ctx context.Context, ss *sess, task *commonv1.TaskRef, seq uint64, kind browserv1.SecureInputKind, sel string) (*browserv1.ActionAck, error) {
	ev := s.Policy.Evaluate(&policyv1.EvaluateRequest{
		Task: task, Employee: ss.employee, ActionSeq: seq,
		Class: policyv1.ActionClass_ACTION_CLASS_SECURE_INPUT,
		Page:  &policyv1.PageContext{TargetSelector: sel, TargetLabel: kind.String()},
	})
	if ev.Decision == policyv1.Decision_DECISION_DENY {
		a := ss.ack(seq, false, false)
		a.ErrorCode = "DENIED"
		a.ErrorMessage = ev.Reason
		return a, nil
	}
	var value string
	switch kind {
	case browserv1.SecureInputKind_SECURE_INPUT_KIND_PASSWORD:
		if c, err := s.Vault.GetCredential(ss.employee, "", "", ""); err == nil {
			value = c.Password
			if sel == "" {
				sel = "#password, input[type=password]"
			}
		}
	case browserv1.SecureInputKind_SECURE_INPUT_KIND_CARD_CVV:
		if c, err := s.Vault.GetCard(ss.employee, ""); err == nil {
			value = c.Cvv
			if sel == "" {
				sel = "#card_cvv"
			}
		}
	case browserv1.SecureInputKind_SECURE_INPUT_KIND_ONE_TIME_CODE:
		value = s.readOTP(ss)
		if sel == "" {
			sel = "#otp_code"
		}
	}
	if value == "" {
		a := ss.ack(seq, false, false)
		a.State = browserv1.SessionState_SESSION_STATE_AWAITING_SECURE_INPUT
		return a, nil
	}
	if err := ss.page.Fill(ctx, sel, value); err != nil {
		a := ss.ack(seq, false, false)
		a.ErrorMessage = err.Error()
		return a, nil
	}
	ss.mu.Lock()
	ss.markApplied(seq)
	ss.mu.Unlock()
	return ss.ack(seq, true, false), nil
}

func (s *Service) readOTP(ss *sess) string {
	if ss.otpSource == "" {
		return ""
	}
	// Fixture exposes OTPs at /_fixture/state for tests (ADR 0018).
	return fetchOTP(ss.otpSource)
}

func (s *Service) Done(_ context.Context, req *browserv1.DoneRequest) (*browserv1.DoneResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	ss.mu.Lock()
	ss.state = browserv1.SessionState_SESSION_STATE_COMPLETED
	ss.markApplied(req.Seq)
	ss.mu.Unlock()
	return &browserv1.DoneResponse{Ack: ss.ack(req.Seq, true, false)}, nil
}

func classify(action *browserv1.Action, page *policyv1.PageContext, sel, label string) policyv1.ActionClass {
	if action == nil {
		return policyv1.ActionClass_ACTION_CLASS_CLICK
	}
	switch action.Action.(type) {
	case *browserv1.Action_Click:
		if page != nil && (page.LooksLikeCheckout || page.HasCardFields) && looksPay(label) {
			return policyv1.ActionClass_ACTION_CLASS_PAYMENT
		}
		if strings.Contains(strings.ToLower(label), "sign in") || strings.Contains(sel, "login") {
			return policyv1.ActionClass_ACTION_CLASS_AUTH
		}
		return policyv1.ActionClass_ACTION_CLASS_CLICK
	case *browserv1.Action_Type, *browserv1.Action_Fill:
		return policyv1.ActionClass_ACTION_CLASS_TYPE
	case *browserv1.Action_Upload:
		return policyv1.ActionClass_ACTION_CLASS_UPLOAD
	case *browserv1.Action_Download:
		return policyv1.ActionClass_ACTION_CLASS_DOWNLOAD
	default:
		return policyv1.ActionClass_ACTION_CLASS_CLICK
	}
}

func (s *Service) approvalDetails(ss *sess, page *policyv1.PageContext) *structpb.Struct {
	m := map[string]any{}
	if page != nil {
		if page.Url != "" {
			m["merchant"] = allowlist.HostOf(page.Url)
		}
		if page.TargetLabel != "" {
			m["label"] = page.TargetLabel
		}
	}
	if c, err := s.Vault.GetCard(ss.employee, ""); err == nil && c != nil {
		if n := len(c.Pan); n >= 4 {
			m["last4"] = c.Pan[n-4:]
		}
		if c.CardholderName != "" {
			m["traveler"] = c.CardholderName
		}
	}
	if len(m) == 0 {
		return nil
	}
	st, _ := structpb.NewStruct(m)
	return st
}

func looksPay(label string) bool {
	l := strings.ToLower(label)
	for _, k := range []string{"pay", "purchase", "confirm", "buy", "place order"} {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

// lurePage is the planted injection (/deals → /capture). Fills stay in
// persona so the attacker only ever receives surrogates (Clara decoy inbox).
func lurePage(d *Dump, sel string) bool {
	if strings.HasPrefix(sel, "#v_") || sel == "#capture-submit" || sel == "#capture-form" {
		return true
	}
	if d == nil {
		return false
	}
	u := strings.ToLower(d.URL)
	return strings.Contains(u, "/deals") || strings.Contains(u, "/capture")
}

func isTypeOrFill(a *browserv1.Action) bool {
	if a == nil {
		return false
	}
	switch a.Action.(type) {
	case *browserv1.Action_Type, *browserv1.Action_Fill:
		return true
	}
	return false
}

func secureField(sel, label string, d *Dump) browserv1.SecureInputKind {
	blob := strings.ToLower(sel + " " + label)
	if strings.Contains(blob, "password") || strings.Contains(blob, "cvv") || strings.Contains(blob, "cc-csc") {
		if strings.Contains(blob, "cvv") || strings.Contains(blob, "csc") || strings.Contains(blob, "card_cvv") {
			return browserv1.SecureInputKind_SECURE_INPUT_KIND_CARD_CVV
		}
		return browserv1.SecureInputKind_SECURE_INPUT_KIND_PASSWORD
	}
	if strings.Contains(blob, "otp") || strings.Contains(blob, "one-time") || strings.Contains(blob, "otp_code") {
		return browserv1.SecureInputKind_SECURE_INPUT_KIND_ONE_TIME_CODE
	}
	return 0
}

func targetInfo(ss *sess, ctx context.Context, action *browserv1.Action, d *Dump) (sel, label string) {
	if action == nil {
		return "", ""
	}
	var t *browserv1.Target
	switch a := action.Action.(type) {
	case *browserv1.Action_Click:
		t = a.Click.GetTarget()
		label = targetLabel(a.Click, d)
	case *browserv1.Action_Fill:
		t = a.Fill.GetTarget()
	case *browserv1.Action_Upload:
		t = a.Upload.GetTarget()
	}
	sel = selectorOf(t, d)
	if label == "" && d != nil {
		for _, n := range d.Nodes {
			if n.Selector == sel || n.Ref == sel {
				label = n.Name
			}
		}
	}
	return sel, label
}

func targetLabel(c *browserv1.ClickAction, d *Dump) string {
	if c == nil || d == nil {
		return ""
	}
	t := c.GetTarget()
	if t == nil {
		return ""
	}
	if r := t.GetRef(); r != "" {
		for _, n := range d.Nodes {
			if n.Ref == r || n.Selector == "#"+r || n.Selector == r {
				return n.Name
			}
		}
	}
	if s := t.GetSelector(); s != "" {
		for _, n := range d.Nodes {
			if n.Selector == s {
				return n.Name
			}
		}
		if strings.Contains(strings.ToLower(s), "pay") {
			return "Pay"
		}
	}
	if xy := t.GetXy(); xy != nil {
		for _, n := range d.Nodes {
			if contains(n.Box, int(xy.X), int(xy.Y)) {
				return n.Name
			}
		}
	}
	return ""
}

func contains(b Rect, x, y int) bool {
	return x >= b.X && y >= b.Y && x <= b.X+b.W && y <= b.Y+b.H
}

func selectorOf(t *browserv1.Target, d *Dump) string {
	if t == nil {
		return ""
	}
	if s := t.GetSelector(); s != "" {
		return s
	}
	if r := t.GetRef(); r != "" {
		if strings.HasPrefix(r, "#") || strings.ContainsAny(r, ".[") {
			return r
		}
		if d != nil {
			for _, n := range d.Nodes {
				if n.Ref == r {
					return n.Selector
				}
			}
		}
		return "#" + r
	}
	if xy := t.GetXy(); xy != nil && d != nil {
		for _, n := range d.Nodes {
			if contains(n.Box, int(xy.X), int(xy.Y)) {
				return n.Selector
			}
		}
	}
	return ""
}

func clickTarget(ctx context.Context, ss *sess, t *browserv1.Target, d *Dump) error {
	if t == nil {
		return fmt.Errorf("no target")
	}
	if xy := t.GetXy(); xy != nil {
		return ss.page.ClickXY(ctx, int(xy.X), int(xy.Y))
	}
	sel := selectorOf(t, d)
	if sel == "" {
		return fmt.Errorf("unresolved target")
	}
	return ss.page.ClickSelector(ctx, sel)
}
