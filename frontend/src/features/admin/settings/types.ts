import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type SmtpEncryption = Schemas['SmtpEncryption']
export type SmtpSettings = Schemas['SmtpSettings']
export type UpdateSmtpSettingsRequest = Schemas['UpdateSmtpSettingsRequest']
export type SmtpTestResponse = Schemas['SmtpTestResponse']
export type SmtpFailure = Schemas['SmtpFailure']
export type AuthSettings = Schemas['AuthSettings']
export type UpdateAuthSettingsRequest = Schemas['UpdateAuthSettingsRequest']
export type LdapEncryption = Schemas['LdapEncryption']
export type CasVersion = Schemas['CasVersion']
export type AuthProviderTestResponse = Schemas['AuthProviderTestResponse']
