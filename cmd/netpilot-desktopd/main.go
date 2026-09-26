//go:build (linux && !android) || windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/seanbao/netpilot/internal/desktophost"
	"github.com/sirupsen/logrus"
)

func run(ctx context.Context, args []string, stdout io.Writer) error {
	var o desktophost.Options
	flags := flag.NewFlagSet("netpilot-desktopd", flag.ContinueOnError)
	flags.StringVar(&o.DataDir, "data-dir", "", "Core data directory (NETPILOT_DATA_DIR)")
	flags.StringVar(&o.RuntimeDir, "runtime-dir", "", "private IPC directory (NETPILOT_RUNTIME_DIR)")
	flags.StringVar(&o.Socket, "socket", "", "Unix socket path in runtime directory")
	flags.StringVar(&o.Listen, "listen", "", "authenticated 127.0.0.1:port IPC address")
	flags.StringVar(&o.TokenFile, "token-file", "", "session token path in runtime directory")
	flags.IntVar(&o.MixedPort, "mixed-port", 0, "loopback HTTP/SOCKS5 port (0 selects a free port)")
	flags.BoolVar(&o.SystemProxy, "system-proxy", false, "apply the user system proxy while running")
	flags.BoolVar(&o.TUN, "tun", false, "also require the privileged OS TUN adapter")
	ready := flags.Bool("print-ready-json", false, "write one JSON ready record to stdout")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional argument")
	}
	logrus.SetOutput(os.Stderr)
	s, err := desktophost.Start(o)
	if err != nil {
		return err
	}
	if *ready {
		if err = json.NewEncoder(stdout).Encode(s.Ready()); err != nil {
			return errors.Join(err, s.Close())
		}
	}
	select {
	case <-ctx.Done():
	case <-s.Done():
	}
	return s.Close()
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
