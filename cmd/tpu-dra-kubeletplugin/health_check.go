/*
 * Copyright The Kubernetes Authors.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package main

import (
	"context"
	"os"
	"path/filepath"
	"time"

	resourceapi "k8s.io/api/resource/v1"
	"k8s.io/klog/v2"
	"k8s.io/utils/ptr"
)

const (
	tpuCheckInterval = 10 * time.Second
)

var (
	Healthy   = resourceapi.DeviceAttribute{StringValue: ptr.To("Healthy")}
	Unhealthy = resourceapi.DeviceAttribute{StringValue: ptr.To("Unhealthy")}
)

// TPUHealthChecker checks the health of TPUs. Currently the health checker is limit
// to just checking for the existence of device in the `dev` directory.
type TPUHealthChecker struct {
	devices      map[string]AllocatableDevice
	devDirectory string
	state        *DeviceState
	stop         chan bool
	tpuGen       string
	// broadcaster notifies WatchHealthStatus subscribers after every
	// probing pass so they send a fresh health report (see
	// device_health_status.go).
	broadcaster *healthBroadcaster
}

// NewTPUHealthChecker returns a TPUHealthChecker object for a given device name.
func NewTPUHealthChecker(devices AllocatableDevices, state *DeviceState, devDirectory string, tpuGen string, broadcaster *healthBroadcaster) *TPUHealthChecker {
	hc := &TPUHealthChecker{
		devices:      make(map[string]AllocatableDevice),
		state:        state,
		devDirectory: devDirectory,
		stop:         make(chan bool),
		tpuGen:       tpuGen,
		broadcaster:  broadcaster,
	}

	// Cloning the device map to avoid interfering with the device manager
	for id, d := range devices {
		hc.devices[id] = *d
	}

	return hc
}

// Start creates a goRoutine that monitors the devDir for changes.
func (hc *TPUHealthChecker) Start(ctx context.Context) error {
	logger := klog.LoggerWithName(klog.FromContext(ctx), "health-checker")
	ctx = klog.NewContext(ctx, logger)
	logger.Info("Starting TPU Health Checker", "numDevices", len(hc.devices))

	for name, device := range hc.devices {
		logger.V(4).Info("Health checker receives device", "device", name, "allocatable", device.allocatable)
	}

	go func() {
		if err := hc.monitorDevDir(ctx); err != nil {
			logger.Error(err, "TPUHealthChecker monitorDevDir error")
		}
	}()

	return nil
}

func (hc *TPUHealthChecker) deviceExists(ctx context.Context, deviceId string) (bool, error) {
	deviceIDs := []string{deviceId}

	for _, id := range deviceIDs {
		if _, err := os.Stat(filepath.Join(hc.devDirectory, id)); err == nil {
			continue
		} else if os.IsNotExist(err) {
			return false, nil
		} else {
			klog.FromContext(ctx).Error(err, "deviceExists check unexpected error", "device", id)
			return false, nil
		}
	}

	return true, nil
}

// monitorDevDir monitors the dev/ directory to see if all the TPU devices are present.
func (hc *TPUHealthChecker) monitorDevDir(ctx context.Context) error {
	logger := klog.FromContext(ctx)
	ticker := time.NewTicker(tpuCheckInterval)
	for {
		select {
		case <-hc.stop:
			close(hc.stop)
			ticker.Stop()
			return nil
		case <-ticker.C:
			for id, d := range hc.devices {
				val, _ := hc.deviceExists(ctx, id)
				if val && !d.allocatable {
					logger.Info("Device is now healthy", "device", id)
					d.allocatable = true
					hc.devices[id] = d
					if err := hc.state.UpdateHealth(ctx, id, true); err != nil {
						logger.Error(err, "Failed to update health", "device", id)
					}
				} else if !val && d.allocatable {
					logger.Info("Device is now unhealthy", "device", id)
					d.allocatable = false
					hc.devices[id] = d
					if err := hc.state.UpdateHealth(ctx, id, false); err != nil {
						logger.Error(err, "Failed to update health", "device", id)
					}
				}
			}
			// Report to the kubelet on every pass, changed or not: the send
			// is the heartbeat which keeps the kubelet's health data fresh
			// (KEP-4680), and vouches only for what this pass verified.
			if hc.broadcaster != nil {
				hc.broadcaster.broadcast()
			}
		}
	}
}

// Stop the listening go routine.
func (hc *TPUHealthChecker) Stop() {
	hc.stop <- true
	<-hc.stop
}
