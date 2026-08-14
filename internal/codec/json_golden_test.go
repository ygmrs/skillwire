package codec

import (
	"path/filepath"
	"testing"

	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/testutil"
)

func TestCommandGolden(t *testing.T) {
	command := domain.Command{Executable: "uv", Arguments: []string{"run", "pytest"}}
	data, err := MarshalIndent(command)
	if err != nil {
		t.Fatal(err)
	}
	testutil.AssertGolden(t, filepath.Join("..", "..", "testdata", "golden", "command.json"), data)
}
