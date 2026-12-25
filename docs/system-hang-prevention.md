# System hang prevention (memory thrash and kernel wedge)

Written after `cachyos` froze on 2026-12-24 while the local LLM (`llama-swap`)
and a game (GTA 6 Recomp, launched by PengVIn) were both running. The machine
spent about two minutes in memory-reclaim livelock, took a kernel page fault,
and stayed frozen until a manual hard reset at 00:44 the next day. Nothing in
the default setup would have stopped it or rebooted it.

This file is two things: the cautionary tale, and the steps to repeat on a new
PC. It assumes CachyOS (systemd 262, mkinitcpio + Limine with
`limine-mkinitcpio-hook`), but the reasoning applies to any systemd machine.

> **Platform note:** this runbook was written on CachyOS with an AMD board
> (`sp5100_tco` watchdog) and an AMD GPU. Intel boards use `iTCO_wdt` instead;
> NVIDIA or other GPU vendors may change module names, the modprobe blacklist,
> or the swap/zram layout. Treat the commands as a template and check each
> section's notes (and `ls /sys/class/watchdog/`) on new hardware.

## TL;DR

- Hardware watchdog loaded from **initramfs**, plus `RuntimeWatchdogSec=30s`.
  On CachyOS, override its `blacklist sp5100_tco` (trap 9).
- `kernel.panic = 10` and `kernel.panic_on_oops = 1` via `sysctl.d`.
- Enable `systemd-oomd`. CachyOS already ships per-slice rules: every user slice
  gets `ManagedOOMMemoryPressure=kill` at 80 % (30 s duration).
- Keep the LLM in its own slice (`llm.slice`) with `MemoryHigh=60%` and
  `MemoryMax=85%`. Percentages scale when RAM grows.
- `llm.slice` must have **no** systemd-oomd kill policy, and neither may any
  ancestor. `memory.high` throttling is counted as memory PSI stall, so an oomd
  rule covering a throttled cgroup can SIGKILL the LLM while it merely exceeded
  its `MemoryHigh`.

## What happened

Boot `-1` (2026-12-24) ended abruptly at 20:06:49. There was **no OOM kill in
the whole boot**: `oom-kill` and `Killed process` have zero matches in
`journalctl -b -1 -k`.

| Time (UTC) | Event |
|---|---|
| 19:40–20:06 | llama-swap serves `qwen4-35b-a3b-balanced` (strata, 358,400 ctx, `--kv-grow`) to omp at `100.64.0.7`, requests every few seconds |
| 20:04:27 | PengVIn Launcher starts |
| 20:04:42 | Game scope starts via `systemd-run --user --scope`; sched_ext BPF scheduler `pengvin` enabled |
| 20:04:48 | First `page allocation failure` (`pengvin:cs0`): anon ≈ 14.2 GiB, shmem 4.6 GiB, Normal zone free 9 MB vs min 60 MB, swap used 9.7 of 63.3 GiB |
| 20:05:03 | `pengvin-send` allocation failure, swap 14.4 GiB |
| 20:06:16 | `kswapd0` allocation failure, swap 19.5 GiB, anon down to 5.6 GiB, `warn_alloc: 75 callbacks suppressed` |
| 20:06:40–43 | Sunshine exits, Moonlight reconnects; llama-swap still answers omp |
| 20:06:48 | BTRFS csum failure on `nvme0n1p4`, inode 4735725 (cause not established; `btrfs device stats` is clean now) |
| 20:06:49 | plasmashell GPF in libQt6Core, then kernel `BUG: unable to handle page fault for address: ffff8adeb15ecf98`. Journal ends |
| 00:44:45 | Next boot (manual reset) |

Why nothing killed the hog:

- `llama-swap.service` drop-in had `MemoryHigh=26G`, `MemoryMax=30G`,
  `MemorySwapMax=infinity`.
- The game scope had `MemoryMax = MemTotal (32,010 MiB) - run.keep_free (8,192 MiB) ≈ 23.3 GiB`
  and `MemorySwapMax=2G`. (PengVIn defaults: `run.keep_free=8192 MiB`,
  `run.swap_max=2048 MiB`; see `apps/pengvin/src/settings.rs` and `run/plan.rs`
  in the PengVIn source.)
- Sum of the caps ≈ 53 GiB on a 31.3 GiB machine. Neither cgroup ever crossed
  its own line, so the kernel memcg OOM killer never fired.
- There was 63 GiB of swap (31.3 GiB zram sized `ram` plus a 32 GiB swapfile)
  and swappiness 150. The kernel preferred endless reclaim and swapping to
  OOM-killing. That is the "thrash window": the machine is alive but every
  allocation goes through direct reclaim, allocations fail, processes sit in D
  state, and the desktop stops responding.
- No watchdog, `panic=0`, `panic_on_oops=0`, `nowatchdog` on the kernel cmdline.
  The final kernel page fault became a permanent freeze, not a reboot.

The 13:40 `GPU mode1 reset` in the same boot was just an ACPI S3
suspend/resume, unrelated.

## The traps (read before copying)

1. **`modules-load.d` is too late for the watchdog.** systemd opens
   `/dev/watchdog0` in `set_manager_settings()` during manager startup, before
   `systemd-modules-load.service` runs. The open gets `ENOENT` and is never
   retried at boot. Only a `daemon-reload`/`daemon-reexec` or the writable
   D-Bus property `RuntimeWatchdogUSec` retries it. So the module must be in
   the initramfs (`MODULES+=(sp5100_tco)`), and a live `daemon-reload` test
   proves nothing about the next boot. Verify after a real reboot.
2. **Do not put `MemoryHigh` on a cgroup covered by a systemd-oomd kill rule.**
   `mm/memcontrol.c` `__mem_cgroup_handle_over_high()` wraps its throttle sleep
   in `psi_memstall_enter()/leave()`. `kernel/sched/psi.c` `test_states()` sets
   `PSI_MEM_FULL` when `tasks[NR_MEMSTALL]` and `NR_RUNNING == NR_MEMSTALL_RUNNING`,
   and `psi_task_change()` walks every ancestor cgroup. On an otherwise idle
   desktop, one throttled task looks like 100 % full pressure for its slice and
   all ancestors. systemd-oomd reads `PRESSURE_TYPE_FULL`
   (`src/oom/oomd-util.c`). Put the throttled unit in a slice with no kill
   policy anywhere above it.
3. **CachyOS ships oomd kill defaults for every user slice.**
   `/usr/lib/systemd/user-generators/cachyos-oomd-generator` writes a type-wide
   `slice.d/10-oomd-per-slice-defaults.conf` with `ManagedOOMSwap=kill`,
   `ManagedOOMMemoryPressure=kill`, `ManagedOOMMemoryPressureLimit=80%`.
   Any new user slice inherits that. A name-specific `llm.slice.d/*.conf`
   drop-in outranks the type-wide `slice.d` (per `systemd.unit`). The system
   manager only applies the same defaults to `system.slice` (drop-in in
   `/usr/lib/systemd/system/system.slice.d/`).
4. **oomd's trigger is pressure, not usage.** Full PSI = fraction of a 10 s
   window in which all tasks in the monitored cgroup were stalled on memory.
   Defaults (systemd 262): 60 % limit, 30 s duration, SwapUsedLimit 90 %. Heavy
   but progressing work (LLM, ComfyUI, a game) has ~0 full PSI and is not
   touched. Only genuine stall triggers a SIGKILL of a descendant leaf cgroup
   (the one with the highest pgscan rate).
5. **The kernel's OOM killer is not a fallback under large swap.** In this
   incident it never ran for two minutes while the box thrashed. Lowering
   swappiness (or shrinking swap) drives the kernel to OOM sooner and shortens
   that window, but it still ends in a kill. The caps and oomd are what make
   the outcome bounded.
6. **Use percentages for byte budgets.** `MemoryHigh=`/`MemoryMax=` accept a
   percentage of installed RAM, so a RAM upgrade or a bigger model does not
   need a number to be re-tuned. `run.keep_free` in PengVIn is absolute MiB,
   but the game's cap (`MemTotal - keep_free`) scales with RAM.
7. **`mkinitcpio -P` alone does not refresh Limine on this box.**
   `/etc/mkinitcpio.d/` is empty (the `limine-mkinitcpio-hook` package owns the
   flow). `/usr/local/bin/mkinitcpio` is a wrapper that warns and offers to run
   `limine-mkinitcpio`. Use `sudo limine-update` (or `sudo limine-mkinitcpio`)
   to rebuild initramfs and refresh the Limine entries; on GRUB or systemd-boot
   hosts, `sudo mkinitcpio -P` (or the distro's initramfs command) is enough.
   `ENABLE_UKI=no` in
   `/etc/limine-entry-tool.conf`, so this is plain initramfs per kernel
   (`mkinitcpio --kernel <ver> --no-cmdline --generate ...` +
   `limine-entry-tool --add-kernel`), not UKIs.
8. **Watchdog alone would not have prevented the two-minute thrash.** systemd
   was alive throughout (it started `Hostname Service` at 20:06:47). The
   watchdog fires only once the machine wedges (here at 20:06:49). It turns a
   frozen box into a reboot about 30 s (or 10 s via panic) later.
9. **CachyOS blacklists the watchdog module.** `cachyos-settings` ships
   `/usr/lib/modprobe.d/blacklist.conf` with `blacklist iTCO_wdt`,
   `blacklist sp5100_tco` and `blacklist wdat_wdt`. `systemd-modules-load`
   applies the kmod deny-list to every entry, so the initrd skips the module
   (`systemd-modules-load[...]: Module 'sp5100_tco' is deny-listed (by kmod)`)
   even when it is in the image and in `/etc/modules-load.d/MODULES.conf`.
   Plain `modprobe sp5100_tco` ignores the blacklist, so a manual
   `modprobe` + `daemon-reload` test passes while the boot still fails.
   Fix: put a `/etc/modprobe.d/blacklist.conf` (same basename; `/etc` precedes
   `/usr/lib` in `modprobe.d(5)`) without the `sp5100_tco` line, keep the other
   two, and rebuild the initramfs so the `modconf` hook copies it in. The `/etc`
   copy masks later cachyos-settings updates to that file; re-check after
   package updates.
10. **An unchanged `/boot` initramfs mtime is not proof of a stale build.**
    mkinitcpio zeroes all in-image timestamps (reproducible build), so a
    rebuild with unchanged inputs is byte-identical and `limine-entry-tool`
    skips the copy (no `Copied:` line). Verify content with `lsinitcpio -a`
    (`sp5100_tco [explicit]`) and `lsinitcpio -l | grep`, not the mtime.

## Setup on a new PC

### 1. Watchdog (hardware) and panic reboot (root)

Check the board first:

```sh
ls /sys/class/watchdog/ && cat /sys/class/watchdog/watchdog0/identity
sudo modprobe sp5100_tco && ls -l /dev/watchdog* && sudo dmesg | tail -5
```

Expected: `/dev/watchdog` and `/dev/watchdog0`, `sp5100-tco: initialized. heartbeat=60 sec`.
AMD FCH boards (B450/B550 etc.) use `sp5100_tco`. Intel boards use `iTCO_wdt`:
then set `MODULES+=(iTCO_wdt)`, omit `blacklist iTCO_wdt` from the
`/etc/modprobe.d/blacklist.conf` override below (keep the other entries), and
verify with `modprobe -b --show-depends iTCO_wdt`. Other vendors or boards
without a hardware watchdog fall back to the `softdog` note below.

```sh
sudo mkdir -p /etc/systemd/system.conf.d
printf '[Manager]\nRuntimeWatchdogSec=30s\n' | sudo tee /etc/systemd/system.conf.d/10-watchdog.conf

sudo mkdir -p /etc/mkinitcpio.conf.d
printf 'MODULES+=(sp5100_tco)\n' | sudo tee /etc/mkinitcpio.conf.d/20-watchdog.conf

# CachyOS blacklists sp5100_tco in /usr/lib/modprobe.d/blacklist.conf (trap 9).
# The same filename in /etc replaces it; keep the other two entries.
sudo mkdir -p /etc/modprobe.d
printf 'blacklist iTCO_wdt\nblacklist wdat_wdt\n' | sudo tee /etc/modprobe.d/blacklist.conf
modprobe -b --show-depends sp5100_tco   # must print the insmod line, not nothing

sudo limine-update          # mkinitcpio -P does NOT rebuild Limine entries here
# On GRUB or systemd-boot hosts, run `sudo mkinitcpio -P` instead (the
# limine-update requirement is Limine-specific).

printf 'kernel.panic = 10\nkernel.panic_on_oops = 1\n' | sudo tee /etc/sysctl.d/99-panic.conf
sudo sysctl --system
```

Notes:

- `sp5100_tco` in `/etc/modules-load.d/` is **not** sufficient for the boot-time
  arming (trap 1). It is harmless to leave one there, but the initramfs entry is
  what makes it work. Prefer removing the modules-load.d file to avoid
  confusion.
- `nowatchdog` on the kernel cmdline does not block systemd from driving
  `/dev/watchdog0`: this machine boots with `nowatchdog` and
  `watchdog0/state=active`. It only disables the kernel's own lockup detectors
  (NMI watchdog, softlockup).
- If the board exposes no hardware watchdog: `softdog` (also from initramfs if
  you want it early) catches a stalled PID 1 while the kernel keeps ticking,
  but it cannot fire when the kernel panics or halts. `panic=10` plus
  `panic_on_oops=1` still covers oopses.

### 2. systemd-oomd (root)

```sh
sudo systemctl enable --now systemd-oomd.service
```

- CachyOS's generator already gives every user slice (and `system.slice`)
  `ManagedOOMMemoryPressure=kill` at 80 %; nothing to write for the default.
  On a distro without that generator, install the `systemd-oomd` package,
  enable the service, and opt each watched slice in with a drop-in, e.g.
  `~/.config/systemd/user/app.slice.d/10-oomd.conf`:

  ```ini
  [Slice]
  ManagedOOMMemoryPressure=kill
  ManagedOOMMemoryPressureLimit=80%
  ManagedOOMSwap=kill
  ```

  then `systemctl --user daemon-reload` (system slice equivalent:
  `/etc/systemd/system/app.slice.d/10-oomd.conf`). `oomd.conf(5)` supplies the
  remaining defaults (30 s pressure duration, 90 % swap limit).
- `oomctl` lists monitored cgroups and their limits. Right after enabling, the
  user slices appear only once the user manager has reported them (a few
  seconds, or after the next login).

### 3. LLM containment (user units)

These three files are tracked in this dotfiles repo under
`systemd/.config/systemd/user/`; `make stow` (or `stow -R -t ~ systemd`)
symlinks them into `~/.config/systemd/user/`. On a machine that already has
plain copies at those paths (written before the files were tracked), `stow`
refuses the collision: run `stow --adopt -t ~ systemd` once (it moves identical
copies into the repo and links them back), then check with `ls -l` that the
three paths are symlinks into the repo.

`~/.config/systemd/user/llama-swap.service.d/memory-guard.conf`:

```ini
# Keep llama-swap's host memory bounded without arming a self-kill.
# llm.slice has no systemd-oomd kill policy, so MemoryHigh only throttles the LLM.
# MemoryMax is the last resort: the kernel OOM-kills llama-server inside this unit.
[Service]
Slice=llm.slice
MemoryHigh=60%
MemoryMax=85%
```

`~/.config/systemd/user/llm.slice`:

```ini
[Unit]
Description=Local LLM slice (llama-swap)

[Slice]
```

`~/.config/systemd/user/llm.slice.d/50-no-oomd.conf`:

```ini
# Keep llm.slice out of systemd-oomd. A memory.high throttle counts as memory
# stall (PSI full), so an oomd kill policy on this slice would SIGKILL the LLM
# when it merely exceeds MemoryHigh. This overrides the CachyOS generator's
# type-wide slice.d default (ManagedOOMMemoryPressure=kill, 80%).
[Slice]
ManagedOOMMemoryPressure=auto
ManagedOOMSwap=auto
```

Apply:

```sh
systemctl --user daemon-reload
systemctl --user restart llama-swap.service
```

(`Slice=` cannot be changed on a running unit; the restart moves the cgroup.)

With 31.25 GiB RAM: `memory.high` becomes ~20.1 GiB (60 %) and `memory.max`
~28.5 GiB (85 %). The exact bytes come from `MemTotal` and change slightly
across boots (a few KiB), so compare approximately. A RAM upgrade recomputes
both percentages automatically.

The game side is already handled by PengVIn: each title runs in a user scope
with `MemoryMax = MemTotal - run.keep_free` and `MemorySwapMax = run.swap_max`
(defaults 8 GiB reserved, 2 GiB swap), and its scope lands in `app.slice`,
which oomd watches. To give the game less (or more) room, change `Reserved
RAM` (`run.keep_free`) in the launcher.

### 4. Other variable workloads (ComfyUI etc.)

Same idea: if you give a workload its own `MemoryHigh`, put it in a slice with
no oomd kill rule above it. Otherwise leave it in `app.slice` and let the
80 % / 30 s rule apply (it only fires on genuine stall).

## Verify after a real reboot

Reboot the machine once, then run:

```sh
systemctl show -p RuntimeWatchdogUSec                      # 30s
cat /sys/class/watchdog/watchdog0/state /sys/class/watchdog/watchdog0/timeout   # active, 30
lsmod | grep sp5100_tco
journalctl -b -k | grep -i sp5100                          # initialized, no error
journalctl -b | grep -c 'deny-listed'                      # 0
sysctl kernel.panic kernel.panic_on_oops                   # 10, 1
systemctl is-active systemd-oomd
oomctl | grep -c llm.slice                                 # 0 (excluded)
systemctl --user show llama-swap -p Slice -p MemoryHigh -p MemoryMax -p ManagedOOMMemoryPressure
#   Slice=llm.slice, MemoryHigh≈60% of MemTotal (~20.1 GiB), MemoryMax≈85% (~28.5 GiB), auto
cat /sys/fs/cgroup/user.slice/user-1000.slice/user@1000.service/llm.slice/llama-swap.service/memory.high
#   ≈20.1 GiB in bytes; exact value varies by a few KiB across boots
```

Paths assume uid 1000 (`user-1000.slice`); substitute `$(id -u)` on another
account.

A live `systemctl daemon-reload` shows the same numbers before a reboot, but
it does not prove the initramfs load; the post-reboot check does.

## If it hangs again

- With the stack above: a kernel oops panics and reboots in ~10 s; a kernel
  wedge is reset by the TCO ≤30 s later.
- If userspace dies while the kernel lives: `Alt+SysRq+R E I S U B` (relax
  kernel.sysrq=1 is already the default here) or the reset button.
- Diagnose from the previous boot: `journalctl --list-boots`,
  `journalctl -b -1 -k | grep -iE 'oom|allocation failure|page fault|watchdog'`.
  `oomctl` reports the current boot only and takes no boot selector.

## Where the facts come from

- kernel `mm/memcontrol.c`: `__mem_cgroup_handle_over_high()` (PSI memstall
  around the `memory.high` throttle sleep)
- kernel `kernel/sched/psi.c`: `test_states()` (`PSI_MEM_FULL` when
  `NR_RUNNING == NR_MEMSTALL_RUNNING`), `psi_task_change()` ancestor walk
- systemd `src/core/main.c`: `set_manager_settings()` opens the watchdog before
  units start; `daemon-reload` repeats it. `src/core/dbus-manager.c`:
  `RuntimeWatchdogUSec` writable property.
- systemd `src/oom/oomd-util.c`: reads `PRESSURE_TYPE_FULL`. `oomd.conf(5)`
  defaults: 60 % / 30 s / 90 % swap.
- `/usr/lib/systemd/user-generators/cachyos-oomd-generator` (per-slice kill
  defaults), `/usr/lib/systemd/system/system.slice.d/10-oomd-per-slice-defaults.conf`
- `/usr/lib/modprobe.d/blacklist.conf` (owned by `cachyos-settings`),
  `modprobe.d(5)` (directory precedence), and the 2026-12-25 10:37:50 journal
  line `Module 'sp5100_tco' is deny-listed (by kmod)`
- `man systemd.resource-control`: `MemoryHigh=` throttles, `MemoryMax=` is the
  in-unit OOM killer, both accept `%` of installed RAM; `type.d/` drop-ins have
  lower precedence than name-specific drop-ins (`man systemd.unit`).
- PengVIn source (`apps/pengvin/src/run/spec.rs`, `run/plan.rs`,
  `settings.rs`): scope `MemoryMax = MemTotal - run.keep_free`, `MemorySwapMax
  = run.swap_max`.
- Incident evidence: `journalctl -b -1` on `cachyos` (2026-12-24 boot).
