// Package region enforces ADR 0011: every write carries a region that must
// match this process's deployment region (CLARA_REGION, default US).
package region

import (
	"os"
	"strings"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Deploy is this process's region. Launch is US-only.
func Deploy() commonv1.Region {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CLARA_REGION"))) {
	case "eu", "region_eu", "REGION_EU":
		return commonv1.Region_REGION_EU
	default:
		return commonv1.Region_REGION_US
	}
}

// Check rejects a request region that is not the deployment region.
// Unspecified is treated as the launch default (US).
func Check(got commonv1.Region) error {
	if got == commonv1.Region_REGION_UNSPECIFIED {
		got = commonv1.Region_REGION_US
	}
	want := Deploy()
	if got != want {
		return status.Errorf(codes.FailedPrecondition, "region mismatch: got %s want %s", got, want)
	}
	return nil
}

// CheckTenant looks at TenantRef.Region (nil tenant is US).
func CheckTenant(t *commonv1.TenantRef) error {
	if t == nil {
		return Check(commonv1.Region_REGION_UNSPECIFIED)
	}
	return Check(t.Region)
}

// CheckEmployee looks at EmployeeRef.Tenant.
func CheckEmployee(e *commonv1.EmployeeRef) error {
	if e == nil {
		return Check(commonv1.Region_REGION_UNSPECIFIED)
	}
	return CheckTenant(e.Tenant)
}
