package tests

import (
	stderrors "errors"
	"fmt"
	"testing"

	infraerr "github.com/infrailab/infrai-go/errors"
)

func TestRegistryHasAllCodes(t *testing.T) {
	if len(infraerr.AllCodes) < 200 {
		t.Fatalf("expected ≥200 codes, got %d", len(infraerr.AllCodes))
	}
	for _, code := range infraerr.AllCodes {
		if _, ok := infraerr.Registry[code]; !ok {
			t.Errorf("Registry missing entry for %q", code)
		}
	}
}

func TestRegistryHTTPStatusIsValid(t *testing.T) {
	for code, spec := range infraerr.Registry {
		if spec.HTTPStatus < 200 || spec.HTTPStatus >= 600 {
			t.Errorf("code %s has impossible HTTPStatus=%d", code, spec.HTTPStatus)
		}
	}
}

func TestRegistryRetryableImpliesBackoff(t *testing.T) {
	for code, spec := range infraerr.Registry {
		if spec.Retryable {
			if spec.Backoff == "" && spec.BaseMs == 0 && spec.MaxAttempts == 0 {
				t.Errorf("code %s is retryable but has no backoff policy", code)
			}
		}
	}
}

func TestInfraiErrorImplementsError(t *testing.T) {
	var e error = infraerr.New(infraerr.CodeUnauthorized, "bad token")
	if e.Error() == "" {
		t.Fatal("Error() empty")
	}
	if !stderrors.Is(e, e) {
		t.Fatal("identity")
	}
}

func TestInfraiErrorFields(t *testing.T) {
	ie := infraerr.NewModule("ai", infraerr.CodeInsufficientCredit, "wallet empty")
	if ie.Code() != "INSUFFICIENT_CREDIT" {
		t.Errorf("Code() = %q", ie.Code())
	}
	if ie.Module() != "ai" {
		t.Errorf("Module() = %q", ie.Module())
	}
	if ie.Retryable() {
		t.Error("INSUFFICIENT_CREDIT must not be retryable")
	}
	if got := fmt.Sprint(ie); got == "" {
		t.Fatal("stringer empty")
	}
}

func TestInfraiErrorRetryableMatchesRegistry(t *testing.T) {
	// any RetryableCodes entry must report Retryable() == true
	for _, code := range infraerr.RetryDefault.RetryableCodes {
		ie := infraerr.New(infraerr.Code(code), "x")
		if !ie.Retryable() {
			t.Errorf("code %s expected Retryable()=true", code)
		}
	}
}

func TestInfraiErrorFromJSON(t *testing.T) {
	body := []byte(`{"code":"UNAUTHORIZED","message":"bad token","http_status":401,"module":"ai"}`)
	ie := infraerr.FromJSON(body, 401)
	if ie == nil {
		t.Fatal("nil InfraiError")
	}
	if ie.Code() != "UNAUTHORIZED" {
		t.Errorf("Code = %q", ie.Code())
	}
	if ie.HTTPStatus != 401 {
		t.Errorf("HTTPStatus = %d", ie.HTTPStatus)
	}
}

func TestInfraiErrorFromJSONWrappedEnvelope(t *testing.T) {
	body := []byte(`{"error":{"code":"INSUFFICIENT_CREDIT","message":"oops"}}`)
	ie := infraerr.FromJSON(body, 402)
	if ie == nil || ie.Code() != "INSUFFICIENT_CREDIT" {
		t.Fatalf("got %+v", ie)
	}
}

func TestInfraiErrorIsRetryable(t *testing.T) {
	retry := infraerr.New(infraerr.CodeInternalError, "")
	if !infraerr.IsRetryable(retry) {
		t.Fatal("INTERNAL_ERROR should be retryable")
	}
	noretry := infraerr.New(infraerr.CodeUnauthorized, "")
	if infraerr.IsRetryable(noretry) {
		t.Fatal("UNAUTHORIZED should not be retryable")
	}
	if infraerr.IsRetryable(nil) {
		t.Fatal("nil should not be retryable")
	}
}

func TestInfraiErrorAsExtractsType(t *testing.T) {
	src := infraerr.New(infraerr.CodeUnauthorized, "bad")
	var err error = fmt.Errorf("wrap: %w", src)
	ie, ok := infraerr.As(err)
	if !ok {
		t.Fatal("expected unwrap")
	}
	if ie.Code() != "UNAUTHORIZED" {
		t.Errorf("got %q", ie.Code())
	}
}

func TestInfraiErrorKnown(t *testing.T) {
	if !infraerr.Known("UNAUTHORIZED") {
		t.Error("UNAUTHORIZED should be known")
	}
	if infraerr.Known("__NOT_A_REAL_CODE__") {
		t.Error("garbage should not be known")
	}
}
