package checkpoint

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/godbus/dbus/v5"
)

const (
	HelperDestName  = "com.cresto.CriuHelper1"
	HelperObjPath   = "/com/cresto/CriuHelper1"
	HelperInterface = "com.cresto.CriuHelper1"
)

type HelperClient interface {
	ValidateProcess(ctx context.Context, pid int) (bool, string, error)
	CheckpointTree(ctx context.Context, pid int, imagesDir, workspaceID string) (bool, string, error)
	RestoreTree(ctx context.Context, imagesDir, workspaceID string) (bool, string, error)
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

func (d *dbusClient) CheckpointTree(ctx context.Context,pid int, imagesDir, workspaceID string) (bool, string, error){
	var success bool
	var logPath, errDetail string

	call := d.obj.CallWithContext(ctx, HelperInterface+".CheckpointTree", 0, uint32(pid), imagesDir, workspaceID)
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

func (c *dbusClient) Close() {
	if c.conn != nil {
		c.conn.Close()
	}
}


