import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  isClusterProfile,
  isInstallDeploymentArtifacts,
  isValidDns1123Label,
  isValidTrustedProxyToken,
  parseTrustedProxiesInput,
} from './deploymentProfile.ts'

describe('installer deploymentProfile helpers', () => {
  it('distinguishes standalone vs multi-node cluster profiles', () => {
    assert.equal(isClusterProfile('standalone'), false)
    assert.equal(isClusterProfile('load_balancer'), true)
    assert.equal(isClusterProfile('kubernetes'), true)
  })

  it('parses comma- and newline-separated trusted proxy inputs cleanly', () => {
    assert.deepEqual(
      parseTrustedProxiesInput('10.0.0.0/8, 172.16.0.0/12\n127.0.0.1/32  ::1/128'),
      ['10.0.0.0/8', '172.16.0.0/12', '127.0.0.1/32', '::1/128'],
    )
    assert.deepEqual(parseTrustedProxiesInput('   , \n '), [])
  })

  it('validates IPv4, IPv6, and CIDR tokens strictly', () => {
    for (const valid of [
      '127.0.0.1',
      '127.0.0.1/32',
      '10.0.0.0/8',
      '192.168.1.0/24',
      '::1',
      '::1/128',
      '2400:cb00::/32',
      '::ffff:10.0.0.1/128',
    ]) {
      assert.equal(isValidTrustedProxyToken(valid), true, `expected valid: ${valid}`)
    }
    for (const invalid of [
      '',
      'example.com',
      '999.0.0.1',
      '10.0.0.0/33',
      '10.0.0.0/-1',
      '::1/129',
      '10.0.0.1/8/8',
      'fe80::1%eth0',
    ]) {
      assert.equal(isValidTrustedProxyToken(invalid), false, `expected invalid: ${invalid}`)
    }
  })

  it('validates Kubernetes DNS-1123 namespace labels strictly', () => {
    assert.equal(isValidDns1123Label('elgo-lms'), true)
    assert.equal(isValidDns1123Label('campus-prod-01'), true)
    assert.equal(isValidDns1123Label('a'), true)
    assert.equal(isValidDns1123Label(''), false)
    assert.equal(isValidDns1123Label('Elgo-LMS'), false)
    assert.equal(isValidDns1123Label('-elgo'), false)
    assert.equal(isValidDns1123Label('elgo_lms'), false)
  })

  it('validates InstallDeploymentArtifacts payloads strictly', () => {
    assert.equal(
      isInstallDeploymentArtifacts({
        profile: 'kubernetes',
        config_written: false,
        files: [
          {
            filename: 'configmap.yaml',
            media_type: 'application/yaml',
            contains_secrets: false,
            content: 'apiVersion: v1\nkind: ConfigMap\n',
          },
          {
            filename: 'secret.yaml',
            media_type: 'application/yaml',
            contains_secrets: true,
            content: 'apiVersion: v1\nkind: Secret\n',
          },
        ],
      }),
      true,
    )
    assert.equal(isInstallDeploymentArtifacts({ profile: 'bogus', files: [] }), false)
  })
})
