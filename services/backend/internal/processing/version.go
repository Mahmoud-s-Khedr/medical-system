package processing

import (
	"crypto/sha256"
	"embed"
	"fmt"
)

// Hash the complete detector and quality implementation, including all numeric
// parameters. Historical outputs retain this exact executable method identity.
//
//go:embed processor.go quality.go
var algorithm embed.FS
var Version = func() string {
	a, _ := algorithm.ReadFile("processor.go")
	q, _ := algorithm.ReadFile("quality.go")
	return fmt.Sprintf("phase1-experimental-%x", sha256.Sum256(append(a, q...)))
}()
