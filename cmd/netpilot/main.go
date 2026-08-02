package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/redaction"
	"github.com/spf13/cobra"
)

func main() {
	if err := rootCommand().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, redaction.String(err.Error()))
		os.Exit(1)
	}
}

func rootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "netpilot",
		Short:         "Preview-stage local-first network path control plane",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.AddCommand(importCommand())
	cmd.AddCommand(compileCommand())
	cmd.AddCommand(redactCommand())
	return cmd
}

func importCommand() *cobra.Command {
	var pretty bool
	cmd := &cobra.Command{
		Use:   "import <profile.yaml>",
		Short: "Import and normalize a mihomo/Clash profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profile, err := appservice.New().ImportProfileFile(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return writeJSON(cmd.OutOrStdout(), profile, pretty)
		},
	}
	cmd.Flags().BoolVar(&pretty, "pretty", true, "pretty-print JSON")
	return cmd
}

func compileCommand() *cobra.Command {
	var out string
	var target string
	var allowSensitiveStdout bool
	var hostExecutionCapabilityPath string
	cmd := &cobra.Command{
		Use:   "compile <profile.yaml>",
		Short: "Compile a source profile into an engine config",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if out == "" && !allowSensitiveStdout {
				return fmt.Errorf("compile output may contain node secrets; pass --out <file> or --allow-sensitive-stdout")
			}
			hostExecutionCapability, err := cliCompileHostExecutionCapability(
				target,
				hostExecutionCapabilityPath,
			)
			if err != nil {
				return err
			}
			result, err := appservice.New().CompileProfileFileAt(
				cmd.Context(),
				args[0],
				target,
				time.Now().Unix(),
				hostExecutionCapability,
			)
			if err != nil {
				return err
			}

			if out != "" {
				if err := writePrivateFile(out, []byte(result.ConfigYAML)); err != nil {
					return fmt.Errorf("write compiled config: %w", err)
				}
				summary := map[string]any{
					"profile_id":  result.ProfileID,
					"target":      result.Target,
					"config_hash": result.ConfigHash,
					"output":      out,
					"warnings":    result.Warnings,
				}
				return writeJSON(cmd.OutOrStdout(), summary, true)
			}

			_, err = fmt.Fprint(cmd.OutOrStdout(), result.ConfigYAML)
			return err
		},
	}
	cmd.Flags().StringVar(&target, "target", "mihomo", "compile target")
	cmd.Flags().StringVar(&out, "out", "", "write compiled config to file")
	cmd.Flags().BoolVar(&allowSensitiveStdout, "allow-sensitive-stdout", false, "allow compiled config on stdout")
	cmd.Flags().StringVar(
		&hostExecutionCapabilityPath,
		"host-execution-capability",
		"",
		"read an explicit Mihomo Host execution capability from JSON",
	)
	return cmd
}

func cliCompileHostExecutionCapability(
	target string,
	path string,
) (*model.TunnelArtifactHostExecutionCapability, error) {
	if target != "mihomo" {
		if path != "" {
			return nil, fmt.Errorf("--host-execution-capability is only valid for the mihomo target")
		}
		return nil, nil
	}
	if path == "" {
		return nil, nil
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read Host execution capability: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var capability model.TunnelArtifactHostExecutionCapability
	if err := decoder.Decode(&capability); err != nil {
		return nil, fmt.Errorf("decode Host execution capability: %w", err)
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return nil, fmt.Errorf("decode Host execution capability: %w", err)
	}
	if err := capability.Validate(); err != nil {
		return nil, fmt.Errorf("validate Host execution capability: %w", err)
	}
	return &capability, nil
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("unexpected trailing JSON value")
		}
		return err
	}
	return nil
}

func redactCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "redact <text>",
		Short: "Redact sensitive network config text",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_ = cmd.Context()
			_, err := fmt.Fprintln(cmd.OutOrStdout(), redaction.String(args[0]))
			return err
		},
	}
	return cmd
}

func writeJSON(writer io.Writer, value any, pretty bool) error {
	encoder := json.NewEncoder(writer)
	if pretty {
		encoder.SetIndent("", "  ")
	}
	return encoder.Encode(value)
}

func writePrivateFile(path string, content []byte) error {
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	closed := false
	installed := false
	defer func() {
		if !closed {
			_ = temporary.Close()
		}
		if !installed {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err := temporary.Chmod(0o600); err != nil {
		return err
	}
	if _, err := temporary.Write(content); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		closed = true
		return err
	}
	closed = true
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	installed = true
	if runtime.GOOS == "windows" {
		return nil
	}
	directoryFile, err := os.Open(directory)
	if err != nil {
		return err
	}
	if err := directoryFile.Sync(); err != nil {
		_ = directoryFile.Close()
		return err
	}
	return directoryFile.Close()
}

func init() {
	cobra.EnableCommandSorting = false
}
