package docker

import (
	"os"
	"os/exec"
)

// shellScript uruchamia bash, a gdy obraz go nie ma, zwykłe sh.
// Nazwa kontenera przychodzi jako $1. Zwykłe wyjście z powłoki daje zawsze
// kod 0, więc każdy inny oznacza, że terminal się nie otworzył lub został przerwany.
const shellScript = `printf 'Terminal kontenera %s (wyjście: exit lub ctrl+d)\n' "$1"
if command -v bash >/dev/null 2>&1; then bash; else sh; fi
exit 0`

// ShellCommand przygotowuje interaktywny terminal w działającym kontenerze.
// Korzysta z programu docker, bo ten obsługuje już tryb surowy terminala
// i zmiany rozmiaru okna. Polecenie kończy się błędem tylko wtedy, gdy terminal
// się nie otworzył lub został przerwany.
func (c *Client) ShellCommand(id, name string) *exec.Cmd {
	cmd := exec.Command("docker",
		// Jawny adres, bo program docker mógłby wybrać inny z ustawionego kontekstu.
		"--host", c.api.DaemonHost(),
		"exec", "--interactive", "--tty",
		// Domyślna sekwencja odłączania zaczyna się od ctrl+p i psuje historię powłoki.
		"--detach-keys", "ctrl-^,ctrl-^",
		id, "sh", "-c", shellScript, "sh", name,
	)
	cmd.Env = append(os.Environ(), "DOCKER_CLI_HINTS=false")
	return cmd
}
