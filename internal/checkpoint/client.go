package checkpoint

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Nexusrex18/cresto/internal/build"
	"github.com/godbus/dbus/v5"
)

const (
	HelperDestName  = "com.cresto.CriuHelper1"
	HelperObjPath   = "/com/cresto/CriuHelper1"
	HelperInterface = "com.cresto.CriuHelper1"
)

type HelperClient interface {
	ValidateProcess(ctx context.Context, pid int) (bool, string, error)
	CheckpointTree(ctx context.Context, pid int, imagesDir, workspaceID string) (bool, string, string, error)
	RestoreTree(ctx context.Context, imagesDir, workspaceID string) (bool, string, error)
	GetVersion(ctx context.Context) (string, error)
}

type dbusClient struct {
	conn *dbus.Conn
	obj  dbus.BusObject
}

func NewHelperClient() (HelperClient, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("connect to system bus: %w", err)
	}

	obj := conn.Object(HelperDestName, dbus.ObjectPath(HelperObjPath))

	// Version handshake
	var helperVersion string
	call := obj.Call("org.freedesktop.DBus.Properties.Get", 0, HelperInterface, "Version")
	if call.Err == nil {
		var variant dbus.Variant
		if err := call.Store(&variant); err == nil {
			if v, ok := variant.Value().(string); ok {
				helperVersion = v
			}
		}
	}
	if helperVersion == "" {
		_ = obj.Call(HelperInterface+".GetVersion", 0).Store(&helperVersion)
	}

	if helperVersion != "" && helperVersion != build.Version {
		conn.Close()
		return nil, fmt.Errorf("cresto-helper version mismatch: CLI=%s daemon=%s\nRun: sudo systemctl restart cresto-helper (or restart cresto-helper)",
			build.Version, helperVersion)
	}

	return &dbusClient{
		conn: conn,
		obj:  obj,
	}, nil
}

func (d *dbusClient) ValidateProcess(ctx context.Context, pid int) (bool, string, error) {
	var eligible bool
	var reason string 

	call := d.obj.CallWithContext(ctx, HelperInterface+".ValidateProcess", 0, uint32(pid))
	if call.Err != nil {
		return false, "", fmt.Errorf("dbus call failed: %w", call.Err)
	}

	err := call.Store(&eligible, &reason)
	if err != nil {
		return false, "", fmt.Errorf("failed to parse dbus response: %w", err)
	}

	slog.Debug("helper validation response", "pid", pid, "eligible", eligible, "reason", reason)
	return eligible, reason, nil
}

func (d *dbusClient) CheckpointTree(ctx context.Context, pid int, imagesDir, workspaceID string) (bool, string, string, error) {
	var success bool
	var logPath, kernelVersion, errDetail string

	call := d.obj.CallWithContext(ctx, HelperInterface+".CheckpointTree", 0, uint32(pid), imagesDir, workspaceID)
	if call.Err != nil {
		return false, "", "", fmt.Errorf("dbus call failed: %w", call.Err)
	}

	err := call.Store(&success, &logPath, &kernelVersion, &errDetail)
	if err != nil {
		return false, "", "", fmt.Errorf("failed to parse dbus response: %w", err)
	}

	if !success {
		return false, logPath, "", fmt.Errorf("helper reported failure: %s", errDetail)
	}

	return success, logPath, kernelVersion, nil
}

func (d *dbusClient) RestoreTree(ctx context.Context, imagesDir, workspaceID string) (bool, string, error){
	var success bool
	var logPath, errDetail string

	call := d.obj.CallWithContext(ctx, HelperInterface+".RestoreTree", 0, imagesDir, workspaceID)
	if call.Err != nil {
		return false, "", fmt.Errorf("dbus call failed: %w", call.Err)
	}	

	err := call.Store(&success, &logPath, &errDetail)
	if err != nil {
		return false, "", fmt.Errorf("failed to parse dbus response: %w", err)
	}

	if !success {
		return false, logPath, fmt.Errorf("helper reported failure: %s", errDetail)
	}

	return success, logPath, nil
}

func (c *dbusClient) GetVersion(ctx context.Context) (string, error) {
	var helperVersion string
	call := c.obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, HelperInterface, "Version")
	if call.Err == nil {
		var variant dbus.Variant
		if err := call.Store(&variant); err == nil {
			if v, ok := variant.Value().(string); ok && v != "" {
				return v, nil
			}
		}
	}
	err := c.obj.CallWithContext(ctx, HelperInterface+".GetVersion", 0).Store(&helperVersion)
	if err != nil {
		return "", err
	}
	return helperVersion, nil
}

func (c *dbusClient) Close() {
	if c.conn != nil {
		c.conn.Close()
	}
}


