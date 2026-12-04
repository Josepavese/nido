package main

import (
	"context"
	"errors"
	"os"

	clijson "github.com/Josepavese/nido/v4/internal/cli"
	"github.com/Josepavese/nido/v4/internal/provider"
	"github.com/Josepavese/nido/v4/internal/ui"
	"github.com/spf13/cobra"
)

func actionVMReclaim(app *appContext) func(cmd *cobra.Command, args []string) {
	return func(cmd *cobra.Command, args []string) {
		jsonOut := jsonEnabled(cmd)
		var opts provider.ReclaimOptions
		if flag := cmd.Flags().Lookup("scratch"); flag != nil {
			opts.ScratchDir, _ = cmd.Flags().GetString("scratch")
		}
		if !jsonOut {
			opts.OnPlan = printReclaimPlan
		}
		result, err := app.Provider.Reclaim(context.Background(), args[0], opts)
		if err != nil {
			reclaimActionError(jsonOut, result, err)
			return
		}
		status := "unchanged"
		if result.Rewritten {
			status = "reclaimed"
		}
		if jsonOut {
			_ = clijson.PrintJSON(clijson.NewResponseOK("vm reclaim", map[string]interface{}{
				"action": map[string]interface{}{
					"name":   args[0],
					"result": status,
				},
				"reclaim": result,
			}))
			return
		}
		if !result.Rewritten {
			ui.Info("No host blocks released for VM %s (%s allocated); original disk kept.", args[0], ui.HumanSize(result.AllocatedBytes))
			return
		}
		ui.Success("Reclaimed %s from VM %s (%s -> %s).", ui.HumanSize(result.ReclaimedBytes), args[0],
			ui.HumanSize(result.AllocatedBytes), ui.HumanSize(result.AfterBytes))
	}
}

func printReclaimPlan(plan provider.ReclaimPlan) {
	ui.Header("Reclaim plan")
	ui.FancyLabel("VM", plan.VM)
	ui.FancyLabel("Disk", plan.DiskPath)
	if plan.BackingPath != "" {
		ui.FancyLabel("Backing", plan.BackingPath)
	}
	ui.FancyLabel("Virtual size", ui.HumanSize(plan.VirtualSizeBytes))
	ui.FancyLabel("Host allocated", ui.HumanSize(plan.AllocatedBytes))
	ui.FancyLabel("Eligible (estimate)", ui.HumanSize(plan.EligibleBytes))
	ui.FancyLabel("Estimated after (worst case)", ui.HumanSize(plan.EstimatedAfterBytes))
	ui.FancyLabel("Data in image", ui.HumanSize(plan.PayloadBytes))
	ui.FancyLabel("Scratch", plan.ScratchDir)
	ui.FancyLabel("Scratch required", ui.HumanSize(plan.ScratchRequiredBytes))
	ui.FancyLabel("Scratch free", ui.HumanSize(plan.ScratchFreeBytes))
	ui.FancyLabel("VM volume free", ui.HumanSize(plan.DiskFreeBytes))
}

func reclaimActionError(jsonOut bool, result provider.ReclaimResult, err error) {
	code := "ERR_RECLAIM_FAILED"
	title := "Disk reclaim failed"
	hint := "Stop the VM, verify qemu-img can read the disk and that the host has enough free space, then retry."
	switch {
	case errors.Is(err, provider.ErrReclaimUnsupported):
		code = "ERR_RECLAIM_UNSUPPORTED"
		title = "Disk layout cannot be reclaimed"
		hint = "Only stopped qcow2 VMs without internal snapshots, bitmaps or external data files can be reclaimed; remove snapshots or keep the current disk."
	case errors.Is(err, provider.ErrReclaimNoSpace):
		code = "ERR_RECLAIM_NO_SPACE"
		title = "Not enough host space to reclaim"
		hint = "Free space on the VM volume or point --scratch at another volume with enough free space, then retry."
	case errors.Is(err, provider.ErrReclaimBusy):
		code = "ERR_RECLAIM_BUSY"
		title = "Another disk operation is using this VM"
		hint = "Wait for the running snapshot or reclaim command to finish, then retry."
	}
	if jsonOut {
		_ = clijson.PrintJSON(clijson.NewResponseError("vm reclaim", code, title, err.Error(), hint,
			map[string]interface{}{"reclaim": result.ReclaimPlan}))
	} else {
		ui.Error("%s: %v", title, err)
	}
	os.Exit(1)
}
