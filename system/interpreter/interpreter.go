// File: system/interpreter/interpreter.go
package interpreter

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"

	"farmer/internal/logger"
	"farmer/system/config"

	"github.com/c-bata/go-prompt"
)

type Shell struct {
	config          config.InterpreterConfig
	appContext      *ApplicationContext
	commandRegistry *CommandRegistry
	promptEngine    *prompt.Prompt

	reader *bufio.Reader
	writer io.Writer

	isRunning bool
	mu        sync.Mutex
}

func NewShell(cfg config.InterpreterConfig) (*Shell, error) {
	if cfg.Prompt == "" {
		cfg.Prompt = "farmer> "
	}
	return &Shell{
		config:          cfg,
		commandRegistry: NewCommandRegistry(),
		reader:          bufio.NewReader(os.Stdin),
		writer:          os.Stdout,
		isRunning:       false,
	}, nil
}

func (s *Shell) GetRegistry() *CommandRegistry { return s.commandRegistry }

// RestoreTerminal resets terminal to sane state.
func (s *Shell) RestoreTerminal() {
	cmd := exec.Command("stty", "sane")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Run()
}

// sttyEcho controls terminal echo. enable=false hides input (for passwords in Boot mode).
func (s *Shell) sttyEcho(enable bool) {
	arg := "echo"
	if !enable {
		arg = "-echo"
	}
	cmd := exec.Command("stty", arg)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Run()
}

// Terminate handles the graceful shutdown of the shell.
// It ensures the FarewellMessage is displayed before os.Exit is called.
func (s *Shell) Terminate() {
	s.stop()
	fmt.Println() // Ensure a newline before the message
	s.ShowMessage(s.config.FarewellMessage)
	s.RestoreTerminal()
	os.Exit(0)
}

func (s *Shell) Run(appCtx *ApplicationContext) error {
	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return fmt.Errorf("shell is already running")
	}
	s.isRunning = true
	s.mu.Unlock()

	s.appContext = appCtx
	s.appContext.Shell = s
	s.appContext.CommandRegistry = s.commandRegistry

	s.ShowMessage(s.config.WelcomeMessage)
	// Note: defer s.ShowMessage(...) works only if Run returns normally.
	// Since we use os.Exit() for CLI termination, we must call Terminate() explicitly.

	s.promptEngine = prompt.New(
		s.executor,
		s.completer,
		prompt.OptionPrefix(s.config.Prompt),
		prompt.OptionLivePrefix(s.changeLivePrefix),
		prompt.OptionTitle("Farmer CLI"),
		prompt.OptionInputTextColor(prompt.Yellow),
		prompt.OptionAddKeyBind(prompt.KeyBind{
			Key: prompt.ControlC,
			Fn: func(b *prompt.Buffer) {
				// Handle Ctrl+C gracefully using the configuration
				s.Terminate()
			},
		}),
	)

	s.promptEngine.Run()
	s.RestoreTerminal()
	return nil
}

func (s *Shell) executor(inputLine string) {
	inputLine = strings.TrimSpace(inputLine)
	if inputLine == "" {
		return
	}

	// Handle direct text commands for exit (backup for registered command)
	if inputLine == "exit" || inputLine == "quit" {
		s.Terminate()
		return
	}

	parts := strings.Fields(inputLine)
	commandName := parts[0]
	args := parts[1:]

	cmd, found := s.commandRegistry.Get(commandName)
	if found {
		s.executeInternalCommand(cmd, args)
		return
	}

	if s.appContext != nil && s.appContext.Scenario != nil {
		node := s.appContext.Scenario.GetActionNode(commandName)
		if node != nil {
			switch node.Type {
			case "command":
				realCmd := node.Action
				if len(args) > 0 {
					realCmd += " " + strings.Join(args, " ")
				}
				logger.Info("Interpreter: Alias triggered.", "alias", commandName, "cmd", realCmd)
				s.executor(realCmd)
				return
			case "space_link":
				_, err := s.appContext.Scenario.Spaces().LoadAndSetSpace(node.Action)
				if err != nil {
					s.ShowError("Failed to switch space", err)
				}
				return
			case "info":
				s.ShowMessage(fmt.Sprintf("[INFO] %s", node.Label))
				return
			case "scenario_trigger":
				adapter := &ScenarioAdapter{Ctx: s.appContext}
				err := s.appContext.Scenario.RunScenario(node.Action, nil, adapter)
				if err != nil {
					s.ShowError("Scenario execution failed", err)
				}
				return
			}
		}
	}

	s.ShowError(fmt.Sprintf("command '%s' not found", commandName), ErrCommandNotFound)
}

func (s *Shell) executeInternalCommand(cmd Command, args []string) {
	cmdCtx, cancelCmd := context.WithCancel(context.Background())
	defer cancelCmd()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		select {
		case <-sigChan:
			fmt.Println("\nCancelling command...")
			cancelCmd()
		case <-cmdCtx.Done():
		}
	}()

	err := cmd.Execute(cmdCtx, s.appContext, args)

	signal.Stop(sigChan)
	close(sigChan)

	if err != nil {
		if errors.Is(err, context.Canceled) {
			s.ShowMessage("Command cancelled.")
		} else if errors.Is(err, ErrExitShell) {
			// This is triggered by the ExitCommand returning ErrExitShell
			s.Terminate()
		} else {
			s.ShowError(fmt.Sprintf("executing '%s'", cmd.Name()), err)
		}
	}
}

// --- IO Helpers ---

func (s *Shell) Ask(promptMsg string) (string, error) {
	fmt.Fprint(s.writer, promptMsg+" ")
	// In Boot mode (Cooked), OS handles echo.
	// In Shell mode (Raw), we must echo manually.
	return s.readBytesUntilNewline(false, s.isRunning)
}

func (s *Shell) AskSecret(promptMsg string) (string, error) {
	fmt.Fprint(s.writer, promptMsg+" ")

	// If in Boot mode (Cooked), disable OS echo to hide password
	if !s.isRunning {
		s.sttyEcho(false)
		defer s.sttyEcho(true) // Re-enable echo after reading
		// We still need manual echo for '*' if we want stars,
		// but standard stty -echo hides everything.
		// To show stars in Cooked mode is hard without switching to Raw.
		// Easier: Accept hidden input (no stars) in Boot, or force Raw mode logic.
		// Let's rely on our manual reader which handles masking IF we prevent OS echo.
	}

	// Always use manual echo logic for secrets to print '*'
	// The readBytesUntilNewline logic below will print '*' if isSecret is true.
	// But in Cooked mode with `stty -echo`, we won't see duplicates.
	val, err := s.readBytesUntilNewline(true, true)

	if !s.isRunning {
		fmt.Fprintln(s.writer) // Print newline after secret in boot mode
	}
	return val, err
}

// readBytesUntilNewline
// isSecret: if true, prints '*' instead of char.
// manualEcho: if true, we print characters ourselves. If false, we assume OS does it.
func (s *Shell) readBytesUntilNewline(isSecret bool, manualEcho bool) (string, error) {
	var line []byte
	buf := make([]byte, 1)

	for {
		n, err := s.reader.Read(buf)
		if err != nil {
			return "", err
		}
		if n == 0 {
			continue
		}

		b := buf[0]

		if b == 3 { // Ctrl+C
			return "", fmt.Errorf("canceled")
		}

		if b == '\n' || b == '\r' {
			if manualEcho {
				fmt.Fprintln(s.writer)
			}
			break
		}

		if b == 127 || b == 8 { // Backspace
			if len(line) > 0 {
				line = line[:len(line)-1]
				if manualEcho {
					fmt.Fprint(s.writer, "\b \b")
				}
			}
			continue
		}

		if b >= 32 {
			line = append(line, b)
			if manualEcho {
				if isSecret {
					fmt.Fprint(s.writer, "*")
				} else {
					fmt.Fprint(s.writer, string(b))
				}
			} else if isSecret {
				// Special case: Boot mode, stty -echo is active (OS echo off).
				// We want stars, so we MUST manual echo even if manualEcho was false passed in logic?
				// Actually, for AskSecret we passed manualEcho=true.
				// So this block handles the stars.
			}
		}
	}

	return strings.TrimSpace(string(line)), nil
}

func (s *Shell) DisplayTable(headers []string, rows [][]string) {
	if len(headers) == 0 && len(rows) == 0 {
		return
	}
	w := tabwriter.NewWriter(s.writer, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	seps := make([]string, len(headers))
	for i, h := range headers {
		seps[i] = strings.Repeat("-", len(h))
	}
	fmt.Fprintln(w, strings.Join(seps, "\t"))
	for _, row := range rows {
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	w.Flush()
	fmt.Fprintln(s.writer)
}

func (s *Shell) changeLivePrefix() (string, bool) { return s.getDynamicPrompt(), true }
func (s *Shell) getDynamicPrompt() string {
	base := s.config.Prompt
	if s.appContext != nil {
		parts := []string{}
		if s.appContext.User != nil {
			if u := s.appContext.User.GetCurrentUser(); u != nil {
				parts = append(parts, u.Username)
			}
		}
		if s.appContext.Ground != nil {
			if g := s.appContext.Ground.GetActiveGround(); g != nil {
				parts = append(parts, "@"+g.Name)
			}
		}
		if s.appContext.Scenario != nil {
			if sp := s.appContext.Scenario.GetCurrentSpace(); sp != nil {
				parts = append(parts, ":"+sp.Name)
			}
		}
		if len(parts) > 0 {
			return fmt.Sprintf("[%s] %s", strings.Join(parts, ""), base)
		}
	}
	return base
}
func (s *Shell) stop()                             { s.mu.Lock(); s.isRunning = false; s.mu.Unlock() }
func (s *Shell) RegisterCommand(cmd Command) error { return s.commandRegistry.Register(cmd) }
func (s *Shell) ShowMessage(msg string)            { fmt.Fprintln(s.writer, msg) }
func (s *Shell) ShowError(ctx string, err error)   { fmt.Fprintf(s.writer, "Error: %s: %v\n", ctx, err) }
