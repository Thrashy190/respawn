// Package docker is the only one that talks to Docker, and it can do little: run the containers Respawn describes
// and reach them by name. Whoever controls Docker controls the machine, so nothing here takes a request's data as is.
package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// ErrNoContainer means there is no container with that name.
var ErrNoContainer = errors.New("no such container")

// Label marks what Respawn made in Docker, with the id of the server it belongs to.
const Label = "respawn.server"

// Client talks to the Docker at DOCKER_HOST, or to the usual socket.
type Client struct{ api *client.Client }

func New() (*Client, error) {
	api, err := client.New(client.FromEnv)
	if err != nil {
		return nil, err
	}
	return &Client{api: api}, nil
}

// Ping checks that Docker answers.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.api.Ping(ctx, client.PingOptions{})
	return err
}

// Spec describes a container to create.
type Spec struct {
	Name     string
	ServerID string
	Image    string
	Env      []string
	Network  string
	// Volume is mounted at Mount.
	Volume string
	Mount  string
	// HostIP and HostPort are where Port, inside the container, is reached.
	HostIP   netip.Addr
	HostPort int
	Port     int
	// Protocol of both ports is tcp or udp.
	Protocol string
	// Entrypoint replaces the image's own, unless it is nil.
	Entrypoint []string
	// MemoryMB is the most memory everything in the container can use.
	MemoryMB int
}

// Container is what Docker says about one.
type Container struct {
	// State is created, running, restarting, exited…
	State string
	// Health is starting, healthy or unhealthy, or "" before the first check.
	Health    string
	ExitCode  int
	OOMKilled bool
	Restarts  int
}

// EnsureImage downloads an image unless it is already here.
func (c *Client) EnsureImage(ctx context.Context, ref string) error {
	_, err := c.api.ImageInspect(ctx, ref)
	if err == nil || !errdefs.IsNotFound(err) {
		return err
	}
	res, err := c.api.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return err
	}
	defer res.Close()
	return res.Wait(ctx)
}

// EnsureNetwork creates a network whose containers reach the internet but not each other.
func (c *Client) EnsureNetwork(ctx context.Context, name string) error {
	_, err := c.api.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
	if err == nil || !errdefs.IsNotFound(err) {
		return err
	}
	_, err = c.api.NetworkCreate(ctx, name, client.NetworkCreateOptions{
		Driver:  "bridge",
		Options: map[string]string{"com.docker.network.bridge.enable_icc": "false"},
	})
	if errdefs.IsConflict(err) {
		return nil // another server made it a moment ago
	}
	return err
}

// Create makes a container without starting it. Docker starts it again after a crash or a reboot, until Stop.
func (c *Client) Create(ctx context.Context, s Spec) error {
	port, err := network.ParsePort(strconv.Itoa(s.Port) + "/" + s.Protocol)
	if err != nil {
		return err
	}
	limit := int64(s.MemoryMB) << 20
	pids := int64(1024)
	_, err = c.api.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: s.Name,
		Config: &container.Config{
			Image:        s.Image,
			Entrypoint:   s.Entrypoint,
			Env:          s.Env,
			ExposedPorts: network.PortSet{port: {}},
			Labels:       map[string]string{Label: s.ServerID},
		},
		HostConfig: &container.HostConfig{
			NetworkMode:   container.NetworkMode(s.Network),
			PortBindings:  network.PortMap{port: {{HostIP: s.HostIP, HostPort: strconv.Itoa(s.HostPort)}}},
			Mounts:        []mount.Mount{{Type: mount.TypeVolume, Source: s.Volume, Target: s.Mount}},
			RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
			LogConfig:     container.LogConfig{Type: "json-file", Config: map[string]string{"max-size": "10m", "max-file": "3"}},
			// Mods are other people's code. The image starts as root to hand its files to an ordinary user, and needs
			// only these privileges for that.
			CapDrop:     []string{"ALL"},
			CapAdd:      []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETGID", "SETUID"},
			SecurityOpt: []string{"no-new-privileges"},
			Resources: container.Resources{
				Memory:     limit,
				MemorySwap: limit, // the same as Memory: no swap, which makes a game stutter
				PidsLimit:  &pids,
			},
		},
	})
	return err
}

func (c *Client) Start(ctx context.Context, name string) error {
	_, err := c.api.ContainerStart(ctx, name, client.ContainerStartOptions{})
	return err
}

// Stop asks a container to end and kills it after wait. One that does not exist is already stopped.
func (c *Client) Stop(ctx context.Context, name string, wait time.Duration) error {
	seconds := int(wait.Seconds())
	_, err := c.api.ContainerStop(ctx, name, client.ContainerStopOptions{Timeout: &seconds})
	return ignoreNotFound(err)
}

// Remove deletes a container, not its volume.
func (c *Client) Remove(ctx context.Context, name string) error {
	_, err := c.api.ContainerRemove(ctx, name, client.ContainerRemoveOptions{Force: true})
	return ignoreNotFound(err)
}

func (c *Client) Inspect(ctx context.Context, name string) (Container, error) {
	res, err := c.api.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if errdefs.IsNotFound(err) {
		return Container{}, ErrNoContainer
	}
	if err != nil {
		return Container{}, err
	}
	st := res.Container.State
	out := Container{State: string(st.Status), ExitCode: st.ExitCode, OOMKilled: st.OOMKilled, Restarts: res.Container.RestartCount}
	if st.Health != nil {
		out.Health = string(st.Health.Status)
	}
	return out, nil
}

func (c *Client) CreateVolume(ctx context.Context, name, serverID string) error {
	_, err := c.api.VolumeCreate(ctx, client.VolumeCreateOptions{Name: name, Labels: map[string]string{Label: serverID}})
	return err
}

func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	_, err := c.api.VolumeRemove(ctx, name, client.VolumeRemoveOptions{})
	return ignoreNotFound(err)
}

// Exec runs a command inside a container and returns what it wrote. There is no shell: each argument arrives as it is.
func (c *Client) Exec(ctx context.Context, name string, cmd ...string) (string, error) {
	created, err := c.api.ExecCreate(ctx, name, client.ExecCreateOptions{AttachStdout: true, AttachStderr: true, Cmd: cmd})
	if errdefs.IsNotFound(err) || errdefs.IsConflict(err) {
		return "", ErrNoContainer // gone, or not running
	}
	if err != nil {
		return "", err
	}
	res, err := c.api.ExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return "", err
	}
	defer res.Close()
	// Reading does not look at ctx: closing the connection is what interrupts it
	defer context.AfterFunc(ctx, res.Close)()

	var out bytes.Buffer
	if _, err := stdcopy.StdCopy(&out, &out, io.LimitReader(res.Reader, 1<<20)); err != nil {
		return "", errors.Join(ctx.Err(), err)
	}
	done, err := c.api.ExecInspect(ctx, created.ID, client.ExecInspectOptions{})
	if err != nil {
		return "", err
	}
	if done.ExitCode != 0 {
		return "", fmt.Errorf("%s ended with %d: %s", cmd[0], done.ExitCode, bytes.TrimSpace(out.Bytes()))
	}
	return out.String(), nil
}

// Logs writes the container's last lines to w and then the new ones, until the container ends or ctx does.
func (c *Client) Logs(ctx context.Context, name string, tail int, w io.Writer) error {
	res, err := c.api.ContainerLogs(ctx, name, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true, Follow: true, Tail: strconv.Itoa(tail)})
	if errdefs.IsNotFound(err) {
		return ErrNoContainer
	}
	if err != nil {
		return err
	}
	defer res.Close()
	_, err = stdcopy.StdCopy(w, w, res)
	return err
}

// Export reads a folder of a container, running or not, as a tar whose names start with the folder's.
func (c *Client) Export(ctx context.Context, name, path string) (io.ReadCloser, error) {
	res, err := c.api.CopyFromContainer(ctx, name, client.CopyFromContainerOptions{SourcePath: path})
	if errdefs.IsNotFound(err) {
		return nil, ErrNoContainer
	}
	return res.Content, err
}

// Import unpacks a tar inside a container's folder.
func (c *Client) Import(ctx context.Context, name, path string, tar io.Reader) error {
	_, err := c.api.CopyToContainer(ctx, name, client.CopyToContainerOptions{DestinationPath: path, Content: tar})
	return err
}

func ignoreNotFound(err error) error {
	if errdefs.IsNotFound(err) {
		return nil
	}
	return err
}

// Usage is what a container takes from the machine.
type Usage struct {
	// CPU is the share of the whole machine's processor, 0 to 100.
	CPU float64 `json:"cpu"`
	// Memory is in bytes, without the files Linux keeps in memory only while there is room.
	Memory int64 `json:"memory"`
}

// Usage measures a running container for a second. One that is off gives ErrNoContainer.
func (c *Client) Usage(ctx context.Context, name string) (Usage, error) {
	res, err := c.api.ContainerStats(ctx, name, client.ContainerStatsOptions{IncludePreviousSample: true})
	if errdefs.IsNotFound(err) {
		return Usage{}, ErrNoContainer
	}
	if err != nil {
		return Usage{}, err
	}
	defer res.Body.Close()
	var s container.StatsResponse
	if err := json.NewDecoder(res.Body).Decode(&s); err != nil {
		return Usage{}, err
	}
	return usage(s)
}

func usage(s container.StatsResponse) (Usage, error) {
	if s.MemoryStats.Usage == 0 {
		return Usage{}, ErrNoContainer
	}
	out := Usage{Memory: int64(s.MemoryStats.Usage - min(s.MemoryStats.Stats["inactive_file"], s.MemoryStats.Usage))}
	now, before := s.CPUStats, s.PreCPUStats
	if now.SystemUsage > before.SystemUsage && now.CPUUsage.TotalUsage > before.CPUUsage.TotalUsage {
		out.CPU = 100 * float64(now.CPUUsage.TotalUsage-before.CPUUsage.TotalUsage) / float64(now.SystemUsage-before.SystemUsage)
	}
	return out, nil
}
