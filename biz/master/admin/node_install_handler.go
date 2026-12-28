package admin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	installStatePending = "pending"
	installStateRunning = "running"
	installStateSuccess = "success"
	installStateFailed  = "failed"

	installStepPending = "pending"
	installStepRunning = "running"
	installStepSuccess = "success"
	installStepFailed  = "failed"
)

var installStepDefs = []struct {
	Key   string
	Label string
}{
	{"connect", "连接 SSH"},
	{"probe", "检测系统与架构"},
	{"download", "获取 Agent 二进制"},
	{"install", "安装并配置服务"},
	{"start", "启动服务"},
	{"wait_online", "等待节点上线"},
}

type installStepSnapshot struct {
	Key    string
	Label  string
	Status string
	Detail string
}

type nodeInstallTask struct {
	ID                string
	OwnerUserID       int
	AgentID           string
	NodeName          string
	APIURL            string
	GatewayID         string
	GatewayName       string
	GatewayConnectURL []string
	State             string
	Message           string
	Steps             []installStepSnapshot
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type nodeInstallTaskSnapshot struct {
	ID                string
	OwnerUserID       int
	AgentID           string
	NodeName          string
	APIURL            string
	GatewayID         string
	GatewayName       string
	GatewayConnectURL []string
	State             string
	Message           string
	Steps             []installStepSnapshot
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type nodeInstallTaskManager struct {
	mu    sync.RWMutex
	tasks map[string]*nodeInstallTask
}

var nodeInstallTasks = newNodeInstallTaskManager()

func newNodeInstallTaskManager() *nodeInstallTaskManager {
	return &nodeInstallTaskManager{tasks: map[string]*nodeInstallTask{}}
}

func (m *nodeInstallTaskManager) create(ownerUserID int, agentID, nodeName, apiURL, gatewayID, gatewayName string, gatewayConnectURL []string) nodeInstallTaskSnapshot {
	now := time.Now()
	task := &nodeInstallTask{
		ID:                uuid.NewString(),
		OwnerUserID:       ownerUserID,
		AgentID:           agentID,
		NodeName:          nodeName,
		APIURL:            apiURL,
		GatewayID:         gatewayID,
		GatewayName:       gatewayName,
		GatewayConnectURL: append([]string(nil), gatewayConnectURL...),
		State:             installStatePending,
		Message:           "安装任务已创建",
		Steps:             make([]installStepSnapshot, 0, len(installStepDefs)),
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	for _, def := range installStepDefs {
		task.Steps = append(task.Steps, installStepSnapshot{
			Key: def.Key, Label: def.Label, Status: installStepPending,
		})
	}
	m.mu.Lock()
	m.pruneLocked(now)
	m.tasks[task.ID] = task
	snapshot := snapshotInstallTaskLocked(task)
	m.mu.Unlock()
	return snapshot
}

func (m *nodeInstallTaskManager) pruneLocked(now time.Time) {
	for id, task := range m.tasks {
		if task.State == installStatePending || task.State == installStateRunning {
			continue
		}
		if now.Sub(task.CreatedAt) > time.Hour {
			delete(m.tasks, id)
		}
	}
	if len(m.tasks) < 512 {
		return
	}
	var oldestID string
	var oldest time.Time
	for id, task := range m.tasks {
		if task.State == installStatePending || task.State == installStateRunning {
			continue
		}
		if oldestID == "" || task.CreatedAt.Before(oldest) {
			oldestID, oldest = id, task.CreatedAt
		}
	}
	if oldestID != "" {
		delete(m.tasks, oldestID)
	}
}

func snapshotInstallTaskLocked(task *nodeInstallTask) nodeInstallTaskSnapshot {
	steps := make([]installStepSnapshot, len(task.Steps))
	copy(steps, task.Steps)
	return nodeInstallTaskSnapshot{
		ID:                task.ID,
		OwnerUserID:       task.OwnerUserID,
		AgentID:           task.AgentID,
		NodeName:          task.NodeName,
		APIURL:            task.APIURL,
		GatewayID:         task.GatewayID,
		GatewayName:       task.GatewayName,
		GatewayConnectURL: append([]string(nil), task.GatewayConnectURL...),
		State:             task.State,
		Message:           task.Message,
		Steps:             steps,
		CreatedAt:         task.CreatedAt,
		UpdatedAt:         task.UpdatedAt,
	}
}

func (m *nodeInstallTaskManager) get(id string) (nodeInstallTaskSnapshot, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	task, ok := m.tasks[id]
	if !ok {
		return nodeInstallTaskSnapshot{}, false
	}
	return snapshotInstallTaskLocked(task), true
}

func (m *nodeInstallTaskManager) setState(id, state, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task, ok := m.tasks[id]
	if !ok {
		return
	}
	task.State = state
	if message != "" {
		task.Message = message
	}
	task.UpdatedAt = time.Now()
}

func (m *nodeInstallTaskManager) setStep(id, key, status, detail string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task, ok := m.tasks[id]
	if !ok {
		return
	}
	for i := range task.Steps {
		if task.Steps[i].Key == key {
			task.Steps[i].Status = status
			task.Steps[i].Detail = detail
			break
		}
	}
	task.UpdatedAt = time.Now()
}

func (m *nodeInstallTaskManager) finish(id, state, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task, ok := m.tasks[id]
	if !ok {
		return
	}
	task.State = state
	task.Message = message
	task.UpdatedAt = time.Now()
}

type installTaskLimiter struct {
	mu     sync.Mutex
	cond   *sync.Cond
	active int
}

var nodeInstallLimiter = newInstallTaskLimiter()

func newInstallTaskLimiter() *installTaskLimiter {
	limiter := &installTaskLimiter{}
	limiter.cond = sync.NewCond(&limiter.mu)
	return limiter
}

func (l *installTaskLimiter) acquire(limit int) {
	if limit < 1 {
		limit = 1
	}
	l.mu.Lock()
	for l.active >= limit {
		l.cond.Wait()
	}
	l.active++
	l.mu.Unlock()
}

func (l *installTaskLimiter) release() {
	l.mu.Lock()
	if l.active > 0 {
		l.active--
	}
	l.cond.Signal()
	l.mu.Unlock()
}

var (
	adminInstallRuntimeOS          = runtime.GOOS
	adminInstallRuntimeArch        = runtime.GOARCH
	adminInstallSelfExecutable     = os.Executable
	adminInstallOnlinePollInterval = time.Second
)

type nodeInstallJob struct {
	appCtx       *app.Context
	taskID       string
	agentID      string
	agentSecret  string
	ssh          sshTarget
	apiURL       string
	releaseTag   string
	binarySource string
	repo         string
	config       conf.Config
	secrets      []string
}

// InstallAdminNode 校验请求、创建 Agent 身份并异步执行 SSH 自动安装任务。
func InstallAdminNode(ctx *app.Context, req *pb.InstallAdminNodeRequest) (*pb.InstallAdminNodeResponse, error) {
	user := currentUser(ctx)
	if user == nil || !user.Valid() {
		return nil, forbiddenErr("invalid admin user")
	}
	cfg := ctx.GetApp().GetConfig()

	name := strings.TrimSpace(req.GetName())
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return nil, invalidErr("invalid node name")
	}
	sshHost, err := validateSSHHost(req.GetSshHost())
	if err != nil {
		return nil, err
	}
	sshPort := req.GetSshPort()
	if sshPort == 0 {
		sshPort = 22
	}
	if sshPort < 1 || sshPort > 65535 {
		return nil, invalidErr("invalid ssh port")
	}
	sshUser, err := validateSSHUser(req.GetSshUser())
	if err != nil {
		return nil, err
	}
	sshPassword, err := validateSSHPassword(req.GetSshPassword())
	if err != nil {
		return nil, err
	}
	apiURL, err := resolveNodeInstallAPIURL(ctx, req.GetApiUrl(), cfg)
	if err != nil {
		return nil, err
	}
	runtimeCfg := ctx.GetApp().GetRuntimeConfig()
	releaseTag, err := resolveInstallReleaseTag(req.GetReleaseTag(), runtimeCfg.AgentReleaseTag)
	if err != nil {
		return nil, err
	}
	binarySource, err := resolveInstallBinarySource(req.GetBinarySource(), cfg)
	if err != nil {
		return nil, err
	}

	agent, err := newAdminAgentIdentity(name, req.GetCode(), req.GetRegion(), req.GetRemark())
	if err != nil {
		return nil, err
	}
	gateway, err := dao.NewMutation(ctx).CreateAdminNodeWithDefaultGateway(user, agent, adminGatewayOptionsFromPB(req.GetGateway()))
	if err != nil {
		return nil, err
	}
	notifyNodeGatewayIfOnline(ctx, agent, gateway)
	item := adminNodeItemFromAgent(ctx, agent, 0, gateway)
	task := nodeInstallTasks.create(user.GetUserID(), agent.AgentID, agent.Name, apiURL,
		gateway.FRPServerID, gateway.Name, gateway.ConnectURLs)
	job := &nodeInstallJob{
		appCtx:       ctx.Background(),
		taskID:       task.ID,
		agentID:      agent.AgentID,
		agentSecret:  agent.Secret,
		ssh:          sshTarget{Host: sshHost, Port: int(sshPort), User: sshUser, Password: sshPassword},
		apiURL:       apiURL,
		releaseTag:   releaseTag,
		binarySource: binarySource,
		repo:         configuredReleaseRepo(cfg),
		config:       cfg,
		secrets:      []string{sshPassword, agent.Secret},
	}
	resp := &pb.InstallAdminNodeResponse{
		Status:  okStatus(),
		TaskId:  task.ID,
		Node:    item,
		State:   installStatePending,
		Message: "安装任务已创建",
	}
	go runNodeInstallJob(job)
	return resp, nil
}

// GetAdminNodeInstallStatus 返回安装任务状态、步骤与节点最新状态；任务按创建管理员隔离。
func GetAdminNodeInstallStatus(ctx *app.Context, req *pb.GetAdminNodeInstallStatusRequest) (*pb.GetAdminNodeInstallStatusResponse, error) {
	taskID := strings.TrimSpace(req.GetTaskId())
	if taskID == "" {
		return nil, invalidErr("task id is required")
	}
	task, ok := nodeInstallTasks.get(taskID)
	if !ok {
		return nil, notFoundErr("install task not found")
	}
	user := currentUser(ctx)
	if user == nil || user.GetUserID() != task.OwnerUserID {
		return nil, notFoundErr("install task not found")
	}
	resp := &pb.GetAdminNodeInstallStatusResponse{
		Status:  okStatus(),
		TaskId:  task.ID,
		State:   task.State,
		Message: task.Message,
		Steps:   make([]*pb.AdminNodeInstallStep, 0, len(task.Steps)),
	}
	for _, step := range task.Steps {
		resp.Steps = append(resp.Steps, &pb.AdminNodeInstallStep{
			Key:    step.Key,
			Label:  step.Label,
			Status: step.Status,
			Detail: step.Detail,
		})
	}
	db := dbOf(ctx)
	var agent models.Agent
	if err := db.Where("agent_id = ?", task.AgentID).First(&agent).Error; err == nil {
		gateway, err := loadNodeGateway(db, agent.AgentID)
		if err != nil {
			return nil, err
		}
		counts := nodeTunnelCounts(db, []string{agent.AgentID})
		resp.Node = adminNodeItemFromAgent(ctx, &agent, counts[agent.AgentID], gateway)
	}
	return resp, nil
}

func normalizeInstallConcurrency(cfg conf.Config) int {
	limit := cfg.Node.InstallConcurrency
	if limit <= 0 {
		limit = 3
	}
	if limit > 32 {
		limit = 32
	}
	return limit
}

func normalizeInstallWaitSeconds(cfg conf.Config) int {
	seconds := cfg.Node.InstallWaitOnlineSeconds
	if seconds <= 0 {
		seconds = 60
	}
	if seconds > 3600 {
		seconds = 3600
	}
	return seconds
}

func runNodeInstallJob(job *nodeInstallJob) {
	nodeInstallLimiter.acquire(normalizeInstallConcurrency(job.config))
	defer nodeInstallLimiter.release()
	nodeInstallTasks.setState(job.taskID, installStateRunning, "")

	// 1. 连接 SSH。
	nodeInstallTasks.setStep(job.taskID, "connect", installStepRunning, "")
	connectCtx, cancelConnect := context.WithTimeout(job.appCtx, 20*time.Second)
	runner, err := adminInstallSSHConnector(connectCtx, job.ssh, 10*time.Second)
	cancelConnect()
	if err != nil {
		detail := sanitizeInstallText(err.Error(), job.secrets...)
		job.failAndRollback("connect", detail, "SSH 连接失败")
		return
	}
	defer runner.Close()
	nodeInstallTasks.setStep(job.taskID, "connect", installStepSuccess,
		fmt.Sprintf("已连接 %s@%s:%d", job.ssh.User, job.ssh.Host, job.ssh.Port))

	// 2. 探测系统与架构。
	nodeInstallTasks.setStep(job.taskID, "probe", installStepRunning, "")
	probeCtx, cancelProbe := context.WithTimeout(job.appCtx, 30*time.Second)
	probeOut, probeErr := runner.Run(probeCtx, "sh -s", strings.NewReader(probeSystemScript))
	cancelProbe()
	if probeErr != nil {
		detail := remoteErrorText(probeOut, probeErr, job.secrets...)
		job.failAndRollback("probe", detail, "系统探测失败")
		return
	}
	_, nodeArch, parseErr := parseNodeSystemProbe(probeOut)
	if parseErr != nil {
		detail := sanitizeInstallText(parseErr.Error(), job.secrets...)
		job.failAndRollback("probe", detail, "系统探测失败")
		return
	}
	nodeInstallTasks.setStep(job.taskID, "probe", installStepSuccess,
		fmt.Sprintf("系统：Linux，架构：%s", nodeArch))

	// 3. 获取 Agent 二进制（GitHub 下载或 Master 推送，auto 自动回退）。
	nodeInstallTasks.setStep(job.taskID, "download", installStepRunning, "")
	downloadDetail, downloadErr := job.runDownloadStep(runner, nodeArch)
	if downloadErr != nil {
		detail := sanitizeInstallText(downloadErr.Error(), job.secrets...)
		job.cleanupTemp(runner)
		job.failAndRollback("download", detail, "获取 Agent 二进制失败")
		return
	}
	nodeInstallTasks.setStep(job.taskID, "download", installStepSuccess, downloadDetail)

	// 4. 安装并配置 systemd 服务（进入该阶段后失败保留 Agent 记录）。
	nodeInstallTasks.setStep(job.taskID, "install", installStepRunning, "")
	isRoot := strings.EqualFold(strings.TrimSpace(job.ssh.User), "root")
	installScript := buildAgentInstallScript(job.agentID, job.agentSecret, job.apiURL)
	installCommand, installStdin := buildRootScriptInvocation(job.ssh.User, job.ssh.Password, installScript)
	installCtx, cancelInstall := context.WithTimeout(job.appCtx, 120*time.Second)
	installOut, installErr := runner.Run(installCtx, installCommand, installStdin)
	cancelInstall()
	if installErr != nil || !strings.Contains(installOut, "FRPP_INSTALL_OK") {
		detail := job.failureDetail(installOut, installErr, isRoot, "安装并配置服务")
		job.cleanupTemp(runner)
		nodeInstallTasks.setStep(job.taskID, "install", installStepFailed, detail)
		nodeInstallTasks.finish(job.taskID, installStateFailed, detail+"（已保留 Agent 记录便于排查与重试，默认网关已保留）")
		return
	}
	installDetail := fmt.Sprintf("已写入 /etc/frpp-v02/agent.env 并注册服务 frpp-agent-v02（AGENT_API_URL=%s", job.apiURL)
	if isLoopbackAPIURL(job.apiURL) {
		installDetail += "；注意：该地址为本机回环地址，远端节点可能无法连接"
	}
	installDetail += "）"
	nodeInstallTasks.setStep(job.taskID, "install", installStepSuccess, installDetail)

	// 5. 启动服务。
	nodeInstallTasks.setStep(job.taskID, "start", installStepRunning, "")
	startCommand, startStdin := buildRootScriptInvocation(job.ssh.User, job.ssh.Password, agentStartScript)
	startCtx, cancelStart := context.WithTimeout(job.appCtx, 60*time.Second)
	startOut, startErr := runner.Run(startCtx, startCommand, startStdin)
	cancelStart()
	if startErr != nil || !strings.Contains(startOut, "FRPP_START_OK") {
		detail := job.failureDetail(startOut, startErr, isRoot, "启动服务")
		nodeInstallTasks.setStep(job.taskID, "start", installStepFailed, detail)
		nodeInstallTasks.finish(job.taskID, installStateFailed, detail+"（已保留 Agent 记录，默认网关已保留；请检查节点 systemd 服务 frpp-agent-v02 日志）")
		return
	}
	nodeInstallTasks.setStep(job.taskID, "start", installStepSuccess, "服务 frpp-agent-v02 已启动")

	// 6. 等待 Agent 上线。
	waitSeconds := normalizeInstallWaitSeconds(job.config)
	nodeInstallTasks.setStep(job.taskID, "wait_online", installStepRunning,
		fmt.Sprintf("等待节点上线（最长 %d 秒）", waitSeconds))
	deadline := time.Now().Add(time.Duration(waitSeconds) * time.Second)
	for {
		if nodeInstallAgentOnline(job.appCtx, job.agentID) {
			detail := fmt.Sprintf("节点已上线（API 地址：%s", job.apiURL)
			if isLoopbackAPIURL(job.apiURL) {
				detail += "；注意：该地址为本机回环地址，远端节点可能无法连接"
			}
			detail += "）"
			nodeInstallTasks.setStep(job.taskID, "wait_online", installStepSuccess, detail)
			nodeInstallTasks.finish(job.taskID, installStateSuccess,
				fmt.Sprintf("安装完成，节点已上线（API 地址：%s），默认网关已创建", job.apiURL))
			return
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		sleep := adminInstallOnlinePollInterval
		if sleep <= 0 {
			sleep = time.Second
		}
		if sleep > remaining {
			sleep = remaining
		}
		timer := time.NewTimer(sleep)
		select {
		case <-job.appCtx.Done():
			timer.Stop()
			detail := "等待上线被取消"
			nodeInstallTasks.setStep(job.taskID, "wait_online", installStepFailed, detail)
			nodeInstallTasks.finish(job.taskID, installStateFailed,
				fmt.Sprintf("Agent 已安装并启动，但等待上线被取消；请检查 Master 对外地址（%s）与节点网络；默认网关已保留", job.apiURL))
			return
		case <-timer.C:
		}
	}
	detail := fmt.Sprintf("等待节点上线超时（%d 秒）", waitSeconds)
	nodeInstallTasks.setStep(job.taskID, "wait_online", installStepFailed, detail)
	nodeInstallTasks.finish(job.taskID, installStateFailed,
		fmt.Sprintf("Agent 已安装并启动，但等待上线超时；请检查 Master 对外地址（%s）、网络/防火墙以及节点 systemd 日志（journalctl -u frpp-agent-v02）；默认网关已保留", job.apiURL))
}

func (job *nodeInstallJob) runDownloadStep(runner remoteCommandRunner, nodeArch string) (string, error) {
	asset := "frp-panel-linux-" + nodeArch
	assetURL := buildDownloadURL(job.repo, job.releaseTag, asset)
	switch job.binarySource {
	case "github":
		return job.downloadFromGitHub(runner, assetURL, asset)
	case "master":
		return job.uploadFromMaster(runner, nodeArch)
	default:
		githubDetail, githubErr := job.downloadFromGitHub(runner, assetURL, asset)
		if githubErr == nil {
			return githubDetail, nil
		}
		if reason := masterPushUnavailableReason(nodeArch); reason != nil {
			return "", fmt.Errorf("GitHub 下载失败：%s；Master 推送不可用：%s", githubErr.Error(), reason.Error())
		}
		masterDetail, masterErr := job.uploadFromMaster(runner, nodeArch)
		if masterErr != nil {
			return "", fmt.Errorf("GitHub 下载失败：%s；Master 推送失败：%s", githubErr.Error(), masterErr.Error())
		}
		return masterDetail + "（GitHub 下载失败后自动回退）", nil
	}
}

func (job *nodeInstallJob) downloadFromGitHub(runner remoteCommandRunner, assetURL, asset string) (string, error) {
	cmdCtx, cancel := context.WithTimeout(job.appCtx, 200*time.Second)
	defer cancel()
	out, err := runner.Run(cmdCtx, "sh -s", strings.NewReader(buildGitHubDownloadScript(assetURL)))
	if err != nil {
		return "", errors.New(remoteErrorText(out, err, job.secrets...))
	}
	if !strings.Contains(out, "FRPP_DOWNLOAD_OK") {
		return "", errors.New("GitHub 下载脚本未返回成功标记")
	}
	return fmt.Sprintf("来源：GitHub 发布资产（tag=%s，文件=%s）", job.releaseTag, asset), nil
}

func (job *nodeInstallJob) uploadFromMaster(runner remoteCommandRunner, nodeArch string) (string, error) {
	if err := masterPushUnavailableReason(nodeArch); err != nil {
		return "", err
	}
	exePath, err := adminInstallSelfExecutable()
	if err != nil {
		return "", fmt.Errorf("读取 Master 可执行文件路径失败：%w", err)
	}
	file, err := os.Open(exePath)
	if err != nil {
		return "", fmt.Errorf("打开 Master 可执行文件失败：%w", err)
	}
	defer file.Close()
	cmdCtx, cancel := context.WithTimeout(job.appCtx, 200*time.Second)
	defer cancel()
	out, err := runner.Run(cmdCtx, uploadMasterBinaryCommand, file)
	if err != nil {
		return "", errors.New(remoteErrorText(out, err, job.secrets...))
	}
	if !strings.Contains(out, "FRPP_UPLOAD_OK") {
		return "", errors.New("上传 Master 二进制未返回成功标记")
	}
	return fmt.Sprintf("来源：Master 自身可执行文件推送（%s/%s）", adminInstallRuntimeOS, adminInstallRuntimeArch), nil
}

func masterPushUnavailableReason(nodeArch string) error {
	if adminInstallRuntimeOS != "linux" {
		return fmt.Errorf("Master 仅支持在 Linux 上向节点推送自身二进制（当前运行环境：%s/%s）", adminInstallRuntimeOS, adminInstallRuntimeArch)
	}
	if adminInstallRuntimeArch != nodeArch {
		return fmt.Errorf("Master 架构 %s 与节点架构 %s 不一致，无法推送", adminInstallRuntimeArch, nodeArch)
	}
	return nil
}

func (job *nodeInstallJob) failureDetail(output string, err error, isRoot bool, action string) string {
	if err == nil {
		return action + "失败：远端脚本未返回成功标记"
	}
	if !isRoot && isSudoFailure(output) {
		return action + "失败：sudo 提权失败（请确认 SSH 用户具备 sudo 权限，且 sudo 密码与 SSH 登录密码一致）"
	}
	return action + "失败：" + remoteErrorText(output, err, job.secrets...)
}

func (job *nodeInstallJob) cleanupTemp(runner remoteCommandRunner) {
	ctx, cancel := context.WithTimeout(job.appCtx, 10*time.Second)
	defer cancel()
	_, _ = runner.Run(ctx, cleanupTempBinaryCommand, nil)
}

func (job *nodeInstallJob) failAndRollback(stepKey, detail, action string) {
	nodeInstallTasks.setStep(job.taskID, stepKey, installStepFailed, detail)
	message := action + "：" + detail
	if err := deleteRolledBackAgent(job.appCtx, job.agentID); err != nil {
		message += "（回滚删除 Agent 记录失败：" + sanitizeInstallText(err.Error(), job.secrets...) + "）"
	} else {
		message += "（已回滚删除新创建的 Agent 节点记录及默认网关）"
	}
	nodeInstallTasks.finish(job.taskID, installStateFailed, message)
}

func deleteRolledBackAgent(ctx *app.Context, agentID string) error {
	return dbOf(ctx).Transaction(func(tx *gorm.DB) error {
		var gateways []models.FRPServer
		if err := tx.Where("agent_id = ?", agentID).Find(&gateways).Error; err != nil {
			return err
		}
		if len(gateways) > 0 {
			gatewayIDs := make([]string, 0, len(gateways))
			for i := range gateways {
				gatewayIDs = append(gatewayIDs, gateways[i].FRPServerID)
			}
			if tx.Migrator().HasTable(&models.FRPClient{}) {
				var bindings int64
				if err := tx.Model(&models.FRPClient{}).Where("frp_server_id IN ?", gatewayIDs).Count(&bindings).Error; err != nil {
					return err
				}
				if bindings != 0 {
					return &app.RespError{Code: pb.RespCode_RESP_CODE_HAS_DEPENDENTS, Message: "gateway still has tunnel bindings"}
				}
			}
			// FRPServer.Agent 外键 OnDelete:RESTRICT，必须先删网关再删 Agent。
			if err := tx.Where("agent_id = ?", agentID).Delete(&models.FRPServer{}).Error; err != nil {
				return err
			}
		}
		return tx.Where("agent_id = ?", agentID).Delete(&models.Agent{}).Error
	})
}

func nodeInstallAgentOnline(ctx *app.Context, agentID string) bool {
	if connections := ctx.GetApp().GetControlConnections(); connections != nil {
		if conn := connections.AgentConnection(agentID); conn != nil && conn.GetOnline() {
			return true
		}
	}
	db := dbOf(ctx)
	var agent models.Agent
	if err := db.Where("agent_id = ?", agentID).First(&agent).Error; err == nil {
		if agent.Maintenance {
			return false
		}
		if !agent.LastSeenAt.IsZero() && time.Since(agent.LastSeenAt) <= nodeOfflineAfter {
			return true
		}
	}
	return false
}
