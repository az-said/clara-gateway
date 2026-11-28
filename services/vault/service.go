// Package vault is clara-vault: gRPC over vaultmem plus decoy inbox (Phase 4).
package vault

import (
	"context"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	vaultv1 "github.com/az-said/clara-gateway/gen/go/clara/vault/v1"
	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/vaultmem"
)

// Service wraps vaultmem.Vault as VaultService (ADR 0020, 0024).
type Service struct {
	vaultv1.UnimplementedVaultServiceServer
	Mem *vaultmem.Vault
	Log *audit.Log
	PCI bool // when false, GetTaskMappings strips CARD_* and keys
}

func New(mem *vaultmem.Vault, log *audit.Log) *Service {
	if mem == nil {
		mem = vaultmem.New()
	}
	if log == nil {
		log = audit.New()
	}
	return &Service{Mem: mem, Log: log, PCI: true}
}

func (s *Service) audit(kind string, task *commonv1.TaskRef, extra map[string]string) *commonv1.AuditRef {
	if extra == nil {
		extra = map[string]string{}
	}
	return s.Log.Append(kind, "clara-vault", task, extra)
}

func (s *Service) GetOrCreatePersona(_ context.Context, req *vaultv1.GetOrCreatePersonaRequest) (*vaultv1.GetOrCreatePersonaResponse, error) {
	rec, created, err := s.Mem.GetOrCreatePersona(req.Employee, req.Provider)
	if err != nil {
		return nil, err
	}
	s.audit("vault.persona.get", nil, map[string]string{"created": boolStr(created)})
	return &vaultv1.GetOrCreatePersonaResponse{Record: rec, Created: created}, nil
}

func (s *Service) AppendPersonaMappings(_ context.Context, req *vaultv1.AppendPersonaMappingsRequest) (*vaultv1.AppendPersonaMappingsResponse, error) {
	s.Mem.AppendPersonaForEmployee(req.Employee, req.Provider, req.Entries)
	s.audit("vault.persona.append", nil, map[string]string{"n": itoa(len(req.Entries))})
	return &vaultv1.AppendPersonaMappingsResponse{}, nil
}

func (s *Service) CreateTaskKeys(_ context.Context, req *vaultv1.CreateTaskKeysRequest) (*vaultv1.CreateTaskKeysResponse, error) {
	keys, handle, err := s.Mem.CreateTaskKeys(req.Task, req.Employee, req.Provider)
	if err != nil {
		return nil, err
	}
	s.audit("vault.keys.create", req.Task, map[string]string{"handle": handle})
	out := &vaultv1.CreateTaskKeysResponse{KeyHandle: handle}
	if s.PCI {
		out.Keys = keys
	}
	return out, nil
}

func (s *Service) GetTaskMappings(_ context.Context, req *vaultv1.GetTaskMappingsRequest) (*vaultv1.GetTaskMappingsResponse, error) {
	m, err := s.Mem.GetTaskMappings(req.Task)
	if err != nil {
		return nil, err
	}
	s.audit("vault.mappings.read", req.Task, nil)
	if !s.PCI {
		m.Keys = nil
		filtered, _ := s.Mem.MappingsForRouter(req.Task)
		m.PersonaEntries = filtered
		m.TaskEntries = nil
	}
	return m, nil
}

func (s *Service) AppendTaskMappings(_ context.Context, req *vaultv1.AppendTaskMappingsRequest) (*vaultv1.AppendTaskMappingsResponse, error) {
	if err := s.Mem.AppendTaskMappings(req.Task, req.Entries); err != nil {
		return nil, err
	}
	s.audit("vault.mappings.append", req.Task, map[string]string{"n": itoa(len(req.Entries))})
	return &vaultv1.AppendTaskMappingsResponse{}, nil
}

func (s *Service) GetVariantDigests(_ context.Context, req *vaultv1.GetVariantDigestsRequest) (*vaultv1.GetVariantDigestsResponse, error) {
	ds, err := s.Mem.VariantDigests(req.Task)
	if err != nil {
		return nil, err
	}
	s.audit("vault.digests.read", req.Task, map[string]string{"n": itoa(len(ds.GetDigests()))})
	return &vaultv1.GetVariantDigestsResponse{Digests: ds}, nil
}

func (s *Service) ShredTask(_ context.Context, req *vaultv1.ShredTaskRequest) (*vaultv1.ShredTaskResponse, error) {
	if err := s.Mem.ShredTask(req.Task); err != nil {
		return nil, err
	}
	return &vaultv1.ShredTaskResponse{Audit: s.audit("vault.shred.task", req.Task, nil)}, nil
}

func (s *Service) ShredEmployee(_ context.Context, req *vaultv1.ShredEmployeeRequest) (*vaultv1.ShredEmployeeResponse, error) {
	if err := s.Mem.ShredEmployee(req.Employee); err != nil {
		return nil, err
	}
	return &vaultv1.ShredEmployeeResponse{Audit: s.audit("vault.shred.employee", nil, nil)}, nil
}

func (s *Service) StoreFile(_ context.Context, req *vaultv1.StoreFileRequest) (*vaultv1.StoreFileResponse, error) {
	meta, err := s.Mem.StoreFile(req)
	if err != nil {
		return nil, err
	}
	s.audit("vault.file.store", req.Task, map[string]string{"class": req.Class.String()})
	return &vaultv1.StoreFileResponse{Meta: meta}, nil
}

func (s *Service) GetFile(_ context.Context, req *vaultv1.GetFileRequest) (*vaultv1.GetFileResponse, error) {
	return s.Mem.GetFile(req.FileId, req.Task)
}

func (s *Service) StoreCredential(_ context.Context, req *vaultv1.StoreCredentialRequest) (*vaultv1.StoreCredentialResponse, error) {
	id := s.Mem.StoreCredential(req.Credential)
	s.audit("vault.cred.store", nil, map[string]string{"id": id})
	return &vaultv1.StoreCredentialResponse{CredentialId: id}, nil
}

func (s *Service) GetCredential(_ context.Context, req *vaultv1.GetCredentialRequest) (*vaultv1.GetCredentialResponse, error) {
	c, err := s.Mem.GetCredential(req.Employee, req.GetSiteDomain(), req.GetName(), req.GetCredentialId())
	if err != nil {
		return nil, err
	}
	return &vaultv1.GetCredentialResponse{Credential: c, Audit: s.audit("vault.cred.read", req.Task, nil)}, nil
}

func (s *Service) StoreCard(_ context.Context, req *vaultv1.StoreCardRequest) (*vaultv1.StoreCardResponse, error) {
	id := s.Mem.StoreCard(req.Card)
	s.audit("vault.card.store", nil, map[string]string{"id": id})
	return &vaultv1.StoreCardResponse{CardId: id}, nil
}

func (s *Service) GetCard(_ context.Context, req *vaultv1.GetCardRequest) (*vaultv1.GetCardResponse, error) {
	c, err := s.Mem.GetCard(req.Employee, req.CardId)
	if err != nil {
		return nil, err
	}
	return &vaultv1.GetCardResponse{Card: c, Audit: s.audit("vault.card.read", req.Task, nil)}, nil
}

func (s *Service) ListDecoyMessages(_ context.Context, req *vaultv1.ListDecoyMessagesRequest) (*vaultv1.ListDecoyMessagesResponse, error) {
	return &vaultv1.ListDecoyMessagesResponse{Messages: s.Mem.ListDecoy(req.Employee, req.Provider)}, nil
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
