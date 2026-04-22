package domain

type VerificationRecord struct {
	WorkerID   string
	Verified   bool
	VerifiedAt string
	Method     string
}

func (r *VerificationRecord) Verify(method, verifiedAt string) {
	r.Verified = true
	r.Method = method
	r.VerifiedAt = verifiedAt
}
