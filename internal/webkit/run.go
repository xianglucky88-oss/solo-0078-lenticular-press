package webkit

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func Run(args []string, all ...Routes) error {
	cfg, err := readConfig(args)
	if err != nil {
		return err
	}
	handler := makeHandler(all)
	if cfg.check != "" {
		checks := map[string]Check{}
		for _, routes := range all {
			for name, check := range routes.Checks {
				checks[name] = check
			}
		}
		return runCheck(handler, checks, cfg.check)
	}
	listener, err := net.Listen("tcp", cfg.address)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 4 * time.Second,
		ReadTimeout:       25 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	closed := make(chan error, 1)
	go func() {
		closed <- server.Serve(listener)
	}()
	fmt.Printf("http://%s\n", listener.Addr())
	select {
	case err := <-closed:
		return err
	case <-ctx.Done():
		deadline, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := server.Shutdown(deadline); err != nil {
			server.Close()
			return err
		}
		if err := <-closed; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
