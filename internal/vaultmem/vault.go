// Package vaultmem is the Phase 3 in-process vault (ADR 0020).
package vaultmem

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"sync"
	"time"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	maskv1 "github.com/az-said/clara-gateway/gen/go/clara/mask/v1"
	vaultv1 "github.com/az-said/clara-gateway/gen/go/clara/vault/v1"
	"github.com/az-said/clara-gateway/internal/dlp"
	"github.com/az-said/clara-gateway/internal/domains"
	"github.com/az-said/clara-gateway/internal/kms"
	"github.com/az-said/clara-gateway/internal/region"
	"github.com/az-said/clara-gateway/internal/swap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type taskRec struct {
	keys     *maskv1.KeyMaterial // hot cache (ADR 0012); nil after shred
	sealedPK []byte              // envelope-wrapped persona key
	sealedTK []byte
	handle   string
	persona  []*commonv1.MappingEntry
	task     []*commonv1.MappingEntry
	employee *commonv1.EmployeeRef
	provider *commonv1.ProviderRef
	shredded bool
}

type fileRec struct {
	meta    *vaultv1.FileMeta
	content []byte
}

// Vault is a memory-only VaultService.
type Vault struct {
	mu          sync.Mutex
	tasks       map[string]*taskRec
	files       map[string]*fileRec
	creds       map[string]*vaultv1.Credential // by employee_id|site
	cards       map[string]*vaultv1.Card       // by employee_id
	virtual     map[string]*vaultv1.Card       // by taskKey
	personas    map[string]*vaultv1.PersonaRecord
	personaKeys map[string][]byte // wrapped personaKey(employee, provider)
	shreddedEmp map[string]bool
	decoy       []*vaultv1.DecoyMessage
	kms         *kms.Master
}

func New() *Vault {
	return &Vault{
		tasks:       map[string]*taskRec{},
		files:       map[string]*fileRec{},
		creds:       map[string]*vaultv1.Credential{},
		cards:       map[string]*vaultv1.Card{},
		virtual:     map[string]*vaultv1.Card{},
		personas:    map[string]*vaultv1.PersonaRecord{},
		personaKeys: map[string][]byte{},
		shreddedEmp: map[string]bool{},
		kms:         kms.FromEnv(),
	}
}

func taskKey(t *commonv1.TaskRef) string {
	if t == nil {
		return ""
	}
	tid := ""
	if t.Tenant != nil {
		tid = t.Tenant.TenantId
	}
	return tid + "/" + t.TaskId
}

func empKey(e *commonv1.EmployeeRef) string {
	if e == nil {
		return ""
	}
	tid := ""
	if e.Tenant != nil {
		tid = e.Tenant.TenantId
	}
	return tid + "/" + e.EmployeeId
}

func providerID(p *commonv1.ProviderRef) string {
	if p == nil || p.ProviderId == "" {
		return "none"
	}
	return p.ProviderId
}

// personaStoreKey is Option B: one record / HMAC key per (employee, provider).
func personaStoreKey(emp *commonv1.EmployeeRef, provider *commonv1.ProviderRef) string {
	return empKey(emp) + "|" + providerID(provider)
}

func (v *Vault) CreateTaskKeys(task *commonv1.TaskRef, emp *commonv1.EmployeeRef, provider *commonv1.ProviderRef) (*maskv1.KeyMaterial, string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := region.CheckEmployee(emp); err != nil {
		return nil, "", err
	}
	if emp != nil && v.shreddedEmp[empKey(emp)] {
		return nil, "", status.Error(codes.FailedPrecondition, "employee shredded")
	}
	sk := personaStoreKey(emp, provider)
	var pk []byte
	if sealed := v.personaKeys[sk]; len(sealed) > 0 {
		var err error
		pk, err = v.kms.Unwrap(sealed)
		if err != nil {
			return nil, "", status.Errorf(codes.Internal, "kms unwrap persona: %v", err)
		}
	} else {
		pk = make([]byte, 32)
		_, _ = rand.Read(pk)
		wrapped, err := v.kms.Wrap(pk)
		if err != nil {
			return nil, "", status.Errorf(codes.Internal, "kms wrap persona: %v", err)
		}
		v.personaKeys[sk] = wrapped
	}
	tk := make([]byte, 32)
	_, _ = rand.Read(tk)
	sp, err := v.kms.Wrap(pk)
	if err != nil {
		return nil, "", status.Errorf(codes.Internal, "kms wrap: %v", err)
	}
	st, err := v.kms.Wrap(tk)
	if err != nil {
		return nil, "", status.Errorf(codes.Internal, "kms wrap: %v", err)
	}
	keys := &maskv1.KeyMaterial{PersonaKey: append([]byte(nil), pk...), TaskKey: tk}
	h := fmt.Sprintf("kh-%d", time.Now().UnixNano())
	v.tasks[taskKey(task)] = &taskRec{keys: keys, sealedPK: sp, sealedTK: st, handle: h, employee: emp, provider: provider}
	return keys, h, nil
}

func (v *Vault) GetTaskMappings(task *commonv1.TaskRef) (*vaultv1.GetTaskMappingsResponse, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	rec, err := v.mustTask(task)
	if err != nil {
		return nil, err
	}
	keys, err := v.material(rec)
	if err != nil {
		return nil, err
	}
	return &vaultv1.GetTaskMappingsResponse{
		PersonaEntries: cloneEntries(rec.persona),
		TaskEntries:    cloneEntries(rec.task),
		Keys:           keys,
	}, nil
}

func (v *Vault) material(rec *taskRec) (*maskv1.KeyMaterial, error) {
	if rec.keys != nil {
		return rec.keys, nil
	}
	pk, err := v.kms.Unwrap(rec.sealedPK)
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, "task shredded")
	}
	tk, err := v.kms.Unwrap(rec.sealedTK)
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, "task shredded")
	}
	rec.keys = &maskv1.KeyMaterial{PersonaKey: pk, TaskKey: tk}
	return rec.keys, nil
}

func (v *Vault) AppendPersonaForEmployee(emp *commonv1.EmployeeRef, provider *commonv1.ProviderRef, entries []*commonv1.MappingEntry) {
	v.mu.Lock()
	defer v.mu.Unlock()
	ek := empKey(emp)
	pk := providerID(provider)
	cloned := cloneEntries(entries)
	for _, rec := range v.tasks {
		if empKey(rec.employee) != ek || rec.shredded {
			continue
		}
		if pk != "none" && providerID(rec.provider) != pk {
			continue
		}
		rec.persona = append(rec.persona, cloneEntries(cloned)...)
	}
}

func (v *Vault) AppendPersonaMappings(task *commonv1.TaskRef, entries []*commonv1.MappingEntry) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	rec, err := v.mustTask(task)
	if err != nil {
		return err
	}
	rec.persona = append(rec.persona, cloneEntries(entries)...)
	return nil
}

func (v *Vault) AppendTaskMappings(task *commonv1.TaskRef, entries []*commonv1.MappingEntry) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	rec, err := v.mustTask(task)
	if err != nil {
		return err
	}
	rec.task = append(rec.task, cloneEntries(entries)...)
	return nil
}

func (v *Vault) ShredTask(task *commonv1.TaskRef) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	rec := v.tasks[taskKey(task)]
	if rec == nil {
		return status.Error(codes.NotFound, "task not found")
	}
	rec.shredded = true
	rec.keys = nil
	rec.sealedPK = nil
	rec.sealedTK = nil
	rec.persona = nil
	rec.task = nil
	delete(v.virtual, taskKey(task))
	return nil
}

func (v *Vault) StoreFile(req *vaultv1.StoreFileRequest) (*vaultv1.FileMeta, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if req != nil && req.Task != nil {
		if err := region.CheckTenant(req.Task.Tenant); err != nil {
			return nil, err
		}
	}
	id := fmt.Sprintf("file-%d", time.Now().UnixNano())
	meta := &vaultv1.FileMeta{
		FileId:         id,
		Task:           req.Task,
		Class:          req.Class,
		RealFilename:   req.RealFilename,
		MaskedFilename: req.MaskedFilename,
		MimeType:       req.MimeType,
		SizeBytes:      uint64(len(req.Content)),
		CreatedAt:      timestamppb.Now(),
	}
	v.files[id] = &fileRec{meta: meta, content: append([]byte(nil), req.Content...)}
	return meta, nil
}

func (v *Vault) GetFile(fileID string, task *commonv1.TaskRef) (*vaultv1.GetFileResponse, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	f := v.files[fileID]
	if f == nil {
		return nil, status.Error(codes.NotFound, "file not found")
	}
	return &vaultv1.GetFileResponse{Meta: f.meta, Content: append([]byte(nil), f.content...)}, nil
}

func (v *Vault) FileByMaskedName(task *commonv1.TaskRef, masked string) (*vaultv1.GetFileResponse, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	tk := taskKey(task)
	for _, f := range v.files {
		if f.meta.MaskedFilename == masked || f.meta.FileId == masked {
			if task == nil || taskKey(f.meta.Task) == tk || tk == "/" {
				return &vaultv1.GetFileResponse{Meta: f.meta, Content: append([]byte(nil), f.content...)}, nil
			}
		}
	}
	return nil, status.Error(codes.NotFound, "file not found")
}

func (v *Vault) StoreCredential(c *vaultv1.Credential) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	if c != nil {
		if err := region.CheckEmployee(c.Employee); err != nil {
			return ""
		}
	}
	if c.CredentialId == "" {
		c.CredentialId = fmt.Sprintf("cred-%d", time.Now().UnixNano())
	}
	k := empKey(c.Employee) + "|" + c.SiteDomain + "|" + c.Name
	v.creds[k] = c
	v.creds[c.CredentialId] = c
	return c.CredentialId
}

func (v *Vault) GetCredential(emp *commonv1.EmployeeRef, siteDomain, name, id string) (*vaultv1.Credential, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if id != "" {
		if c := v.creds[id]; c != nil {
			return c, nil
		}
	}
	ek := empKey(emp)
	for _, c := range v.creds {
		if empKey(c.Employee) != ek {
			continue
		}
		if name != "" && c.Name == name {
			return c, nil
		}
		if siteDomain != "" && (c.SiteDomain == siteDomain || suffix(siteDomain, c.SiteDomain)) {
			return c, nil
		}
	}
	return nil, status.Error(codes.NotFound, "credential not found")
}

func (v *Vault) StoreCard(c *vaultv1.Card) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	if c != nil {
		if err := region.CheckEmployee(c.Employee); err != nil {
			return ""
		}
	}
	if c.CardId == "" {
		c.CardId = fmt.Sprintf("card-%d", time.Now().UnixNano())
	}
	v.cards[empKey(c.Employee)] = c
	v.cards[c.CardId] = c
	return c.CardId
}

func (v *Vault) GetCard(emp *commonv1.EmployeeRef, cardID string) (*vaultv1.Card, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if cardID != "" {
		if c := v.cards[cardID]; c != nil {
			return c, nil
		}
	}
	if c := v.cards[empKey(emp)]; c != nil {
		return c, nil
	}
	return nil, status.Error(codes.NotFound, "card not found")
}

func (v *Vault) StoreVirtualCard(task *commonv1.TaskRef, c *vaultv1.Card) error {
	if task == nil || c == nil {
		return status.Error(codes.InvalidArgument, "task and card required")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.virtual[taskKey(task)] = c
	return nil
}

// GetCardForSubmit prefers a task-scoped virtual card (Phase 7) over the
// employee's stored instrument. PCI: still vault/browser only.
func (v *Vault) GetCardForSubmit(emp *commonv1.EmployeeRef, task *commonv1.TaskRef) (*vaultv1.Card, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if task != nil {
		if c := v.virtual[taskKey(task)]; c != nil {
			return c, nil
		}
	}
	if c := v.cards[empKey(emp)]; c != nil {
		return c, nil
	}
	return nil, status.Error(codes.NotFound, "card not found")
}

func (v *Vault) mustTask(task *commonv1.TaskRef) (*taskRec, error) {
	rec := v.tasks[taskKey(task)]
	if rec == nil {
		return nil, status.Error(codes.NotFound, "task not found")
	}
	if rec.shredded {
		return nil, status.Error(codes.FailedPrecondition, "task shredded")
	}
	return rec, nil
}

func cloneEntries(in []*commonv1.MappingEntry) []*commonv1.MappingEntry {
	out := make([]*commonv1.MappingEntry, 0, len(in))
	for _, e := range in {
		if e == nil {
			continue
		}
		out = append(out, proto.Clone(e).(*commonv1.MappingEntry))
	}
	return out
}

func suffix(host, domain string) bool {
	return host == domain || len(host) > len(domain) && host[len(host)-len(domain)-1] == '.' && host[len(host)-len(domain):] == domain
}

func (v *Vault) AppendDecoy(msg *vaultv1.DecoyMessage) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if msg.MessageId == "" {
		msg.MessageId = fmt.Sprintf("decoy-%d", time.Now().UnixNano())
	}
	if msg.ReceivedAt == nil {
		msg.ReceivedAt = timestamppb.Now()
	}
	v.decoy = append(v.decoy, proto.Clone(msg).(*vaultv1.DecoyMessage))
}

func (v *Vault) ListDecoy(emp *commonv1.EmployeeRef, provider *commonv1.ProviderRef) []*vaultv1.DecoyMessage {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []*vaultv1.DecoyMessage
	ek := empKey(emp)
	pk := ""
	if provider != nil && provider.ProviderId != "" {
		pk = provider.ProviderId
	}
	for _, m := range v.decoy {
		if emp != nil && ek != "/" && empKey(m.Employee) != ek {
			continue
		}
		if pk != "" && providerID(m.Provider) != pk {
			continue
		}
		out = append(out, proto.Clone(m).(*vaultv1.DecoyMessage))
	}
	return out
}

// TokenizeOutbound replaces real variants for an agent-bound payload (PCI:
// CARD_* still substituted here, inside the vault).
func (v *Vault) TokenizeOutbound(task *commonv1.TaskRef, text string) (string, error) {
	m, err := v.GetTaskMappings(task)
	if err != nil {
		return "", err
	}
	all := swap.AllMappings(m.PersonaEntries, m.TaskEntries)
	return swap.Replace(text, all, swap.Tokenize), nil
}

// MappingsForRouter strips CARD_* so PAN never leaves the PCI boundary.
func (v *Vault) MappingsForRouter(task *commonv1.TaskRef) ([]*commonv1.MappingEntry, error) {
	m, err := v.GetTaskMappings(task)
	if err != nil {
		return nil, err
	}
	var out []*commonv1.MappingEntry
	for _, e := range swap.AllMappings(m.PersonaEntries, m.TaskEntries) {
		if e.Type == commonv1.PiiType_PII_TYPE_CARD_PAN || e.Type == commonv1.PiiType_PII_TYPE_CARD_CVV || e.Type == commonv1.PiiType_PII_TYPE_CARD_EXPIRY {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

func (v *Vault) VariantDigests(task *commonv1.TaskRef) (*commonv1.VariantDigestSet, error) {
	m, err := v.GetTaskMappings(task)
	if err != nil {
		return nil, err
	}
	key := m.Keys.GetTaskKey()
	if len(key) == 0 {
		key = m.Keys.GetPersonaKey()
	}
	var digests [][]byte
	for _, e := range swap.AllMappings(m.PersonaEntries, m.TaskEntries) {
		for _, variant := range e.RealVariants {
			digests = append(digests, dlp.Digest(key, variant))
		}
		if e.RealCanonical != "" {
			digests = append(digests, dlp.Digest(key, e.RealCanonical))
		}
	}
	return &commonv1.VariantDigestSet{
		DigestKeyId:          "task",
		NormalizationVersion: dlp.NormalizationVersion,
		Digests:              digests,
	}, nil
}

// ScanOutbound is the DLP tap: HMAC key never leaves the vault (ADR 0026).
func (v *Vault) ScanOutbound(task *commonv1.TaskRef, payload []byte) ([]dlp.Hit, error) {
	m, err := v.GetTaskMappings(task)
	if err != nil {
		return nil, err
	}
	ds, err := v.VariantDigests(task)
	if err != nil {
		return nil, err
	}
	key := m.Keys.GetTaskKey()
	if len(key) == 0 {
		key = m.Keys.GetPersonaKey()
	}
	return dlp.Scan(payload, key, ds.GetDigests()), nil
}

// DetokenizeInbound restores non-card reals for the employee channel.
func (v *Vault) DetokenizeInbound(task *commonv1.TaskRef, text string) (string, error) {
	entries, err := v.MappingsForRouter(task)
	if err != nil {
		return "", err
	}
	return swap.Replace(text, entries, swap.Detokenize), nil
}

func (v *Vault) GetOrCreatePersona(emp *commonv1.EmployeeRef, provider *commonv1.ProviderRef) (*vaultv1.PersonaRecord, bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := region.CheckEmployee(emp); err != nil {
		return nil, false, err
	}
	if emp != nil && v.shreddedEmp[empKey(emp)] {
		return nil, false, status.Error(codes.FailedPrecondition, "employee shredded")
	}
	k := personaStoreKey(emp, provider)
	if rec := v.personas[k]; rec != nil {
		return proto.Clone(rec).(*vaultv1.PersonaRecord), false, nil
	}
	reg := region.Deploy()
	if emp != nil && emp.Tenant != nil && emp.Tenant.Region != commonv1.Region_REGION_UNSPECIFIED {
		reg = emp.Tenant.Region
	}
	h := sha256.Sum256([]byte(k))
	n := binary.BigEndian.Uint16(h[4:6]) % 10000
	rec := &vaultv1.PersonaRecord{
		Employee: emp,
		Provider: provider,
		Region:   reg,
		Persona: &maskv1.Persona{
			DecoyEmail:     fmt.Sprintf("p%x@%s", h[:4], domains.RelayDomain()),
			RelayPhoneE164: fmt.Sprintf("+1555010%04d", n),
		},
		CreatedAt: timestamppb.Now(),
		UpdatedAt: timestamppb.Now(),
	}
	v.personas[k] = rec
	return proto.Clone(rec).(*vaultv1.PersonaRecord), true, nil
}

func (v *Vault) ShredEmployee(emp *commonv1.EmployeeRef) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	ek := empKey(emp)
	v.shreddedEmp[ek] = true
	prefix := ek + "|"
	for k := range v.personas {
		if k == ek || strings.HasPrefix(k, prefix) {
			delete(v.personas, k)
		}
	}
	for k := range v.personaKeys {
		if k == ek || strings.HasPrefix(k, prefix) {
			delete(v.personaKeys, k)
		}
	}
	for _, rec := range v.tasks {
		if empKey(rec.employee) == ek {
			rec.shredded = true
			rec.keys = nil
			rec.sealedPK = nil
			rec.sealedTK = nil
			rec.persona = nil
			rec.task = nil
		}
	}
	return nil
}

func (v *Vault) Shredded(task *commonv1.TaskRef) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	rec := v.tasks[taskKey(task)]
	return rec != nil && rec.shredded
}
