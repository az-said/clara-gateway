// Package audit is the hash-chained, append-only log (spec §10, Phase 5).
package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Log is an in-process hash chain. Payload must already be redacted.
// When CLARA_AUDIT_PATH is set, each entry is also appended as JSONL (SOC 2).
type Log struct {
	mu    sync.Mutex
	seq   uint64
	prev  []byte
	items []*policyv1.AuditEntry
	path  string
}

func New() *Log {
	return &Log{path: strings.TrimSpace(os.Getenv("CLARA_AUDIT_PATH"))}
}

// Append records one event. payload keys/values must not contain real PII.
func (l *Log) Append(kind, actor string, task *commonv1.TaskRef, payload map[string]string) *commonv1.AuditRef {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	canon := canonical(payload)
	h := Hash(l.prev, l.seq, kind, actor, taskID(task), canon)
	st, _ := structpb.NewStruct(stringMap(payload))
	ent := &policyv1.AuditEntry{
		AuditPartition: "mem",
		Sequence:       l.seq,
		At:             timestamppb.Now(),
		TaskId:         taskID(task),
		Actor:          actor,
		Kind:           kind,
		Payload:        st,
		PrevHash:       append([]byte(nil), l.prev...),
		EntryHash:      h,
	}
	if task != nil && task.Tenant != nil {
		ent.Tenant = task.Tenant
		ent.Region = task.Tenant.Region
	}
	l.items = append(l.items, ent)
	l.prev = h
	l.persistLocked(ent)
	return &commonv1.AuditRef{AuditPartition: "mem", Sequence: l.seq, EntryHash: h}
}

func (l *Log) persistLocked(ent *policyv1.AuditEntry) {
	if l.path == "" || ent == nil {
		return
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_ = json.NewEncoder(f).Encode(entryJSON(ent))
}

func (l *Log) Items(taskIDFilter string) []*policyv1.AuditEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []*policyv1.AuditEntry
	for _, e := range l.items {
		if taskIDFilter == "" || e.TaskId == taskIDFilter {
			out = append(out, e)
		}
	}
	return out
}

func (l *Log) Verify() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return Verify(l.items)
}

// Export is JSONL of the verified chain (SOC 2 evidence, Phase 7). Payloads
// must already be redacted; this does not re-scan for PII.
func (l *Log) Export(taskIDFilter string) ([]byte, error) {
	items := l.Items(taskIDFilter)
	if err := Verify(items); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, e := range items {
		if err := enc.Encode(entryJSON(e)); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// Hash is SHA-256(prev || seq || kind || actor || task || canonical payload).
func Hash(prev []byte, seq uint64, kind, actor, taskID, canon string) []byte {
	h := sha256.New()
	h.Write(prev)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], seq)
	h.Write(buf[:])
	h.Write([]byte(kind))
	h.Write([]byte{0})
	h.Write([]byte(actor))
	h.Write([]byte{0})
	h.Write([]byte(taskID))
	h.Write([]byte{0})
	h.Write([]byte(canon))
	return h.Sum(nil)
}

func Verify(items []*policyv1.AuditEntry) error {
	var prev []byte
	for _, e := range items {
		canon := ""
		if e.Payload != nil {
			m := map[string]string{}
			for k, v := range e.Payload.Fields {
				m[k] = v.GetStringValue()
			}
			canon = canonical(m)
		}
		want := Hash(prev, e.Sequence, e.Kind, e.Actor, e.TaskId, canon)
		if hex.EncodeToString(want) != hex.EncodeToString(e.EntryHash) {
			return fmt.Errorf("audit: hash mismatch at seq %d", e.Sequence)
		}
		if hex.EncodeToString(prev) != hex.EncodeToString(e.PrevHash) {
			return fmt.Errorf("audit: prev-hash mismatch at seq %d", e.Sequence)
		}
		prev = e.EntryHash
	}
	return nil
}

func Hex(b []byte) string { return hex.EncodeToString(b) }

func entryJSON(e *policyv1.AuditEntry) map[string]any {
	payload := map[string]string{}
	if e.Payload != nil {
		for k, v := range e.Payload.Fields {
			payload[k] = v.GetStringValue()
		}
	}
	return map[string]any{
		"sequence":   e.Sequence,
		"kind":       e.Kind,
		"actor":      e.Actor,
		"task_id":    e.TaskId,
		"payload":    payload,
		"prev_hash":  hex.EncodeToString(e.PrevHash),
		"entry_hash": hex.EncodeToString(e.EntryHash),
	}
}

func taskID(t *commonv1.TaskRef) string {
	if t == nil {
		return ""
	}
	return t.TaskId
}

func canonical(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b []byte
	for _, k := range keys {
		b = append(b, k...)
		b = append(b, '=')
		b = append(b, m[k]...)
		b = append(b, '\n')
	}
	return string(b)
}

func stringMap(m map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
