import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  CLOUD_HOSTING_TRUSTED_PROXIES_PRESET,
  estimateSingleNodeCapacity,
  formatBytesCompact,
  inferDefaultHostingEnvironment,
  inferDefaultServerTier,
  isInstallHostProfile,
  LOCAL_LAN_TRUSTED_PROXIES_PRESET,
  mergeTrustedProxyPreset,
  recommendDeploymentProfile,
  TRUSTED_PROXY_LOCAL_PRESET,
  TRUSTED_PROXY_PRIVATE_PRESET,
} from './recommendation.ts'
import type { InstallHostProfile } from './types.ts'

const GIB = 1024 * 1024 * 1024

function makeHost(
  cpu_cores: number,
  ramGiB: number,
  diskFreeGiB = 50,
  runtime: InstallHostProfile['runtime'] = 'bare_metal',
): InstallHostProfile {
  return {
    cpu_cores,
    memory_bytes: Math.round(ramGiB * GIB),
    disk_free_bytes: Math.round(diskFreeGiB * GIB),
    runtime,
    os: 'linux',
    arch: 'amd64',
  }
}

describe('installer recommendation engine', () => {
  it('validates InstallHostProfile payloads strictly', () => {
    assert.equal(isInstallHostProfile(makeHost(4, 8, 45, 'bare_metal')), true)
    assert.equal(isInstallHostProfile(makeHost(2, 4, 20, 'kubernetes')), true)
    assert.equal(isInstallHostProfile({ ...makeHost(2, 4), cpu_cores: 0 }), false)
    assert.equal(isInstallHostProfile({ ...makeHost(2, 4), runtime: 'nomad' }), false)
    assert.equal(isInstallHostProfile(null), false)
  })

  it('infers default hosting environment and server tier accurately', () => {
    assert.equal(inferDefaultHostingEnvironment(makeHost(4, 8, 50, 'bare_metal'), '127.0.0.1'), 'local_lan')
    assert.equal(inferDefaultHostingEnvironment(makeHost(4, 8, 50, 'bare_metal'), 'db.cloud.internal'), 'cloud_hosting')
    assert.equal(inferDefaultHostingEnvironment(makeHost(4, 8, 50, 'container'), '127.0.0.1'), 'cloud_hosting')
    assert.equal(inferDefaultHostingEnvironment(makeHost(4, 8, 50, 'kubernetes'), '127.0.0.1'), 'cloud_hosting')

    assert.equal(inferDefaultServerTier(makeHost(4, 8, 50, 'bare_metal')), 'vps_dedicated')
    assert.equal(inferDefaultServerTier(makeHost(4, 8, 50, 'container')), 'vps_dedicated')
    assert.equal(inferDefaultServerTier(makeHost(4, 8, 50, 'kubernetes')), 'k8s_cluster')
    assert.equal(inferDefaultServerTier(null), 'vps_dedicated')
  })

  it('estimates conservative single-node capacity across hardware tiers', () => {
    assert.equal(estimateSingleNodeCapacity(makeHost(1, 2)), 150)
    assert.equal(estimateSingleNodeCapacity(makeHost(2, 1)), 150)
    assert.equal(estimateSingleNodeCapacity(makeHost(2, 2)), 400)
    assert.equal(estimateSingleNodeCapacity(makeHost(2, 4)), 400)
    assert.equal(estimateSingleNodeCapacity(makeHost(4, 4)), 1200)
    assert.equal(estimateSingleNodeCapacity(makeHost(4, 8)), 1200)
    assert.equal(estimateSingleNodeCapacity(makeHost(8, 16)), 2500)
    assert.equal(estimateSingleNodeCapacity(makeHost(8, 8)), 1200)
    assert.equal(estimateSingleNodeCapacity(null), 400)
  })

  it('recommends standalone with local_lan defaults for school LAN host under capacity', () => {
    const rec = recommendDeploymentProfile({
      hostProfile: makeHost(2, 4, 40),
      concurrentExamUsers: 100,
      requireHighAvailability: false,
      hostingEnvironment: 'local_lan',
      serverTier: 'vps_dedicated',
    })
    assert.equal(rec.recommendedProfile, 'standalone')
    assert.equal(rec.estimatedSingleNodeCapacity, 400)
    assert.equal(rec.recommendedNodes, 1)
    assert.equal(rec.serverFit, 'comfortable')
    assert.equal(rec.reasonCode, 'standalone_sufficient')
    assert.ok(rec.tips.includes('standalone_simple_ops'))
    assert.deepEqual(rec.suggestedFormDefaults, {
      sslMode: 'prefer',
      s3ForcePathStyle: true,
      trustedProxiesPreset: LOCAL_LAN_TRUSTED_PROXIES_PRESET,
      guidanceHintKey: 'local_lan_standalone',
    })
  })

  it('never recommends kubernetes for standard_pc even above 3000 concurrent users', () => {
    const recLarge = recommendDeploymentProfile({
      hostProfile: makeHost(4, 8, 80, 'bare_metal'),
      concurrentExamUsers: 5000,
      requireHighAvailability: false,
      hostingEnvironment: 'local_lan',
      serverTier: 'standard_pc',
    })
    assert.equal(recLarge.recommendedProfile, 'load_balancer')
    assert.equal(recLarge.reasonCode, 'standard_pc_scale_load_balancer')
    assert.equal(recLarge.recommendedNodes, 5)
    assert.equal(recLarge.serverFit, 'undersized')
    assert.ok(recLarge.tips.includes('standard_pc_no_kubernetes'))
    assert.deepEqual(recLarge.suggestedFormDefaults, {
      sslMode: 'prefer',
      s3ForcePathStyle: true,
      trustedProxiesPreset: LOCAL_LAN_TRUSTED_PROXIES_PRESET,
      guidanceHintKey: 'local_lan_load_balancer',
    })

    const recHA = recommendDeploymentProfile({
      hostProfile: makeHost(4, 8, 80, 'bare_metal'),
      concurrentExamUsers: 150,
      requireHighAvailability: true,
      hostingEnvironment: 'local_lan',
      serverTier: 'standard_pc',
    })
    assert.equal(recHA.recommendedProfile, 'load_balancer')
    assert.equal(recHA.reasonCode, 'standard_pc_ha_load_balancer')
    assert.equal(recHA.recommendedNodes, 2)
    assert.ok(recHA.tips.includes('standard_pc_no_kubernetes'))

    const recSmall = recommendDeploymentProfile({
      hostProfile: makeHost(4, 8, 80, 'bare_metal'),
      concurrentExamUsers: 200,
      requireHighAvailability: false,
      hostingEnvironment: 'local_lan',
      serverTier: 'standard_pc',
    })
    assert.equal(recSmall.recommendedProfile, 'standalone')
    assert.equal(recSmall.reasonCode, 'standalone_sufficient')
  })

  it('flags low disk space (< 2 GB) as tight on standalone and emits disk tip', () => {
    const rec = recommendDeploymentProfile({
      hostProfile: makeHost(4, 8, 1.2),
      concurrentExamUsers: 150,
      requireHighAvailability: false,
      hostingEnvironment: 'cloud_hosting',
      serverTier: 'vps_dedicated',
    })
    assert.equal(rec.recommendedProfile, 'standalone')
    assert.equal(rec.serverFit, 'tight')
    assert.ok(rec.tips.includes('low_disk_local_storage'))
    assert.deepEqual(rec.suggestedFormDefaults, {
      sslMode: 'require',
      s3ForcePathStyle: false,
      trustedProxiesPreset: CLOUD_HOSTING_TRUSTED_PROXIES_PRESET,
      guidanceHintKey: 'cloud_hosting_standalone',
    })
  })

  it('recommends load_balancer on VPS when load exceeds single-node capacity or HA is enabled', () => {
    const recOver = recommendDeploymentProfile({
      hostProfile: makeHost(4, 8, 80),
      concurrentExamUsers: 2000,
      requireHighAvailability: false,
      hostingEnvironment: 'cloud_hosting',
      serverTier: 'vps_dedicated',
    })
    assert.equal(recOver.recommendedProfile, 'load_balancer')
    assert.equal(recOver.estimatedSingleNodeCapacity, 1200)
    assert.equal(recOver.recommendedNodes, 2)
    assert.equal(recOver.serverFit, 'undersized')
    assert.equal(recOver.reasonCode, 'exceeds_single_node')
    assert.deepEqual(recOver.suggestedFormDefaults, {
      sslMode: 'require',
      s3ForcePathStyle: false,
      trustedProxiesPreset: CLOUD_HOSTING_TRUSTED_PROXIES_PRESET,
      guidanceHintKey: 'cloud_hosting_load_balancer',
    })

    const recHA = recommendDeploymentProfile({
      hostProfile: makeHost(4, 8, 60),
      concurrentExamUsers: 200,
      requireHighAvailability: true,
      hostingEnvironment: 'cloud_hosting',
      serverTier: 'vps_dedicated',
    })
    assert.equal(recHA.recommendedProfile, 'load_balancer')
    assert.equal(recHA.recommendedNodes, 2)
    assert.equal(recHA.serverFit, 'comfortable')
    assert.equal(recHA.reasonCode, 'ha_required')
  })

  it('recommends standalone on 8 vCPU / 16 GiB VPS for 2000 users with tight headroom', () => {
    const rec = recommendDeploymentProfile({
      hostProfile: makeHost(8, 16, 100),
      concurrentExamUsers: 2000,
      requireHighAvailability: false,
      hostingEnvironment: 'cloud_hosting',
      serverTier: 'vps_dedicated',
    })
    assert.equal(rec.recommendedProfile, 'standalone')
    assert.equal(rec.estimatedSingleNodeCapacity, 2500)
    assert.equal(rec.recommendedNodes, 1)
    assert.equal(rec.serverFit, 'tight')
    assert.ok(rec.tips.includes('tight_headroom_host'))
  })

  it('recommends kubernetes for >3000 users on vps_dedicated with LB alternative tip', () => {
    const rec = recommendDeploymentProfile({
      hostProfile: makeHost(4, 8, 80),
      concurrentExamUsers: 5000,
      requireHighAvailability: false,
      hostingEnvironment: 'cloud_hosting',
      serverTier: 'vps_dedicated',
    })
    assert.equal(rec.recommendedProfile, 'kubernetes')
    assert.equal(rec.recommendedNodes, 5)
    assert.equal(rec.serverFit, 'undersized')
    assert.equal(rec.reasonCode, 'large_scale_kubernetes')
    assert.ok(rec.tips.includes('lb_alternative_for_large_scale'))
    assert.ok(rec.tips.includes('prepare_s3_and_proxy'))
    assert.equal(rec.suggestedFormDefaults.guidanceHintKey, 'cloud_hosting_kubernetes')
  })

  it('recommends kubernetes whenever serverTier is k8s_cluster or runtime is kubernetes', () => {
    const recByTier = recommendDeploymentProfile({
      hostProfile: makeHost(4, 8, 60, 'bare_metal'),
      concurrentExamUsers: 150,
      requireHighAvailability: false,
      hostingEnvironment: 'local_lan',
      serverTier: 'k8s_cluster',
    })
    assert.equal(recByTier.recommendedProfile, 'kubernetes')
    assert.equal(recByTier.reasonCode, 'k8s_cluster_selected')
    assert.equal(recByTier.recommendedNodes, 2)
    assert.deepEqual(recByTier.suggestedFormDefaults, {
      sslMode: 'prefer',
      s3ForcePathStyle: true,
      trustedProxiesPreset: LOCAL_LAN_TRUSTED_PROXIES_PRESET,
      guidanceHintKey: 'local_lan_kubernetes',
    })

    const recByRuntime = recommendDeploymentProfile({
      hostProfile: makeHost(2, 4, 20, 'kubernetes'),
      concurrentExamUsers: 100,
      requireHighAvailability: false,
      hostingEnvironment: 'cloud_hosting',
      serverTier: 'k8s_cluster',
    })
    assert.equal(recByRuntime.recommendedProfile, 'kubernetes')
    assert.equal(recByRuntime.reasonCode, 'kubernetes_runtime')
    assert.equal(recByRuntime.suggestedFormDefaults.sslMode, 'require')
    assert.equal(recByRuntime.suggestedFormDefaults.s3ForcePathStyle, false)
  })

  it('formats byte values and deduplicates trusted proxy quick presets', () => {
    assert.equal(formatBytesCompact(8 * GIB), '8 GB')
    assert.equal(formatBytesCompact(45.2 * GIB), '45 GB')
    assert.equal(formatBytesCompact(1.5 * GIB), '1.5 GB')
    assert.equal(formatBytesCompact(512 * 1024 * 1024), '512 MB')

    const first = mergeTrustedProxyPreset('', TRUSTED_PROXY_LOCAL_PRESET)
    assert.equal(first, '127.0.0.1/32')
    const second = mergeTrustedProxyPreset(first, TRUSTED_PROXY_PRIVATE_PRESET)
    assert.equal(second, '127.0.0.1/32, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16')
    const dedup = mergeTrustedProxyPreset(second, TRUSTED_PROXY_LOCAL_PRESET)
    assert.equal(dedup, second)
  })
})
