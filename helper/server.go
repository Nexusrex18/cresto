package helper

import (
	"fmt"
	"log/slog"

	"github.com/Nexusrex18/cresto/internal/build"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

const (
	DestName  = "com.cresto.CriuHelper1"
	ObjPath   = "/com/cresto/CriuHelper1"
	Interface = "com.cresto.CriuHelper1"
)

type CriuHelper struct{}

func (h *CriuHelper) GetVersion() (string, *dbus.Error) {
	return build.Version, nil
}

func (h *CriuHelper) ValidateProcess(caller dbus.Sender, rootPID uint32) (bool, string, *dbus.Error) {
	slog.Info("ValidateProcess requested", "pid", rootPID, "caller", caller)

	eligible, reason := RunCriuCheck(int(rootPID))

	return eligible, reason, nil
}

func (h *CriuHelper) CheckpointTree(caller dbus.Sender, rootPID uint32, imagesDir string, workspaceID string) (bool, string, string, string, *dbus.Error) {
	slog.Info("CheckpointTree requested", "pid", rootPID, "workspace", workspaceID)

	res, err := DumpTree(int(rootPID), imagesDir)
	if err != nil {
		slog.Error("Checkpoint failed", "err", err, "output", res.LogPath)
		return false, res.LogPath, "", res.ErrorDetail, dbus.MakeFailedError(err)
	}

	return res.Success, res.LogPath, res.KernelVersion, "", nil
}

func (h *CriuHelper) RestoreTree(caller dbus.Sender, imagesDir string, workspaceID string) (bool, string, string, *dbus.Error) {
	slog.Info("RestoreTree requested", "workspace", workspaceID)

	success, logPath, err := RestoreTree(imagesDir)
	if err != nil {
		slog.Error("Restore failed", "err", err, "output", logPath)
		return false, "", logPath, dbus.MakeFailedError(err)
	}

	return success, logPath, "", nil
}

type Server struct {
	conn *dbus.Conn
}

func NewServer() (*Server, error) {
	return &Server{}, nil
}

func (s *Server) Start() error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("connect to system bus: %w", err)
	}
	s.conn = conn

	helperImpl := &CriuHelper{}
	err = conn.Export(helperImpl, ObjPath, Interface)
	if err != nil {
		return fmt.Errorf("export dbus interface: %w", err)
	}

	propsSpec := prop.Map{
		Interface: {
			"Version": {
				Value:    build.Version,
				Writable: false,
				Emit:     prop.EmitFalse,
			},
		},
	}
	_, err = prop.Export(conn, dbus.ObjectPath(ObjPath), propsSpec)
	if err != nil {
		slog.Warn("failed to export dbus properties", "err", err)
	}

	reply, err := conn.RequestName(DestName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return fmt.Errorf("request name: %w", err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return fmt.Errorf("name %s already taken on the system bus", DestName)
	}

	return nil
}

func (s *Server) Stop() {
	if s.conn != nil {
		s.conn.Close()
	}
}
