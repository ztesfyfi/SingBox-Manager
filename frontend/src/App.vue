<script setup lang="ts">
import { onMounted, ref } from 'vue'

const apiStatus = ref('检查中')
const version = ref('0.1.0-dev')

onMounted(async () => {
  try {
    const response = await fetch('/api/health')
    const result = await response.json()
    apiStatus.value = result.status === 'ok' ? '运行正常' : '异常'
  } catch {
    apiStatus.value = '未连接'
  }
})
</script>

<template>
  <el-container class="layout">
    <el-aside width="220px" class="sidebar">
      <div class="brand">SingBox<span>Manager</span></div>
      <el-menu default-active="overview" class="menu">
        <el-menu-item index="overview">总览</el-menu-item>
        <el-menu-item index="nodes" disabled>节点管理（开发中）</el-menu-item>
        <el-menu-item index="subscriptions" disabled>订阅管理（开发中）</el-menu-item>
        <el-menu-item index="traffic" disabled>流量统计（开发中）</el-menu-item>
        <el-menu-item index="settings" disabled>系统设置（开发中）</el-menu-item>
      </el-menu>
      <div class="sidebar-foot">个人服务器管理面板</div>
    </el-aside>
    <el-container>
      <el-header class="topbar">
        <span>控制台 / 总览</span>
        <el-tag type="info" effect="plain">版本 {{ version }}</el-tag>
      </el-header>
      <el-main class="content">
        <div class="page-heading">
          <div><h1>服务器总览</h1><p>管理 sing-box 服务与服务器运行状态</p></div>
          <el-tag :type="apiStatus === '运行正常' ? 'success' : 'warning'">{{ apiStatus }}</el-tag>
        </div>
        <el-row :gutter="16">
          <el-col :xs="24" :sm="12" :lg="8">
            <el-card shadow="never" class="metric">
              <div class="metric-label">面板 API</div><div class="metric-value">{{ apiStatus }}</div>
              <div class="metric-note">Go 后端连接状态</div>
            </el-card>
          </el-col>
          <el-col :xs="24" :sm="12" :lg="8">
            <el-card shadow="never" class="metric">
              <div class="metric-label">sing-box</div><div class="metric-value muted">待检测</div>
              <div class="metric-note">尚未接管或修改现有服务</div>
            </el-card>
          </el-col>
          <el-col :xs="24" :sm="12" :lg="8">
            <el-card shadow="never" class="metric">
              <div class="metric-label">数据库</div><div class="metric-value">SQLite</div>
              <div class="metric-note">本地轻量存储</div>
            </el-card>
          </el-col>
        </el-row>
        <el-card shadow="never" class="notice">
          <template #header>安全提示</template>
          当前为开发框架，尚未启用公网登录入口。部署时请保持后端仅监听 127.0.0.1，并通过 HTTPS 反向代理访问。不要在未备份和确认的情况下接管现有 Hiddify 服务。
        </el-card>
      </el-main>
    </el-container>
  </el-container>
</template>
