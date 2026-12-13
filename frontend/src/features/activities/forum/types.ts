import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type Forum = Schemas['Forum']
export type ForumType = Schemas['ForumType']
export type CreateForumRequest = Schemas['CreateForumRequest']
export type UpdateForumRequest = Schemas['UpdateForumRequest']
export type ForumAuthor = Schemas['ForumAuthor']
export type ForumThread = Schemas['ForumThread']
export type ForumThreadList = Schemas['ForumThreadList']
export type CreateForumThreadRequest = Schemas['CreateForumThreadRequest']
export type UpdateForumThreadRequest = Schemas['UpdateForumThreadRequest']
export type ForumPost = Schemas['ForumPost']
export type ForumPostList = Schemas['ForumPostList']
export type CreateForumPostRequest = Schemas['CreateForumPostRequest']
export type UpdateForumPostRequest = Schemas['UpdateForumPostRequest']
export type RealtimeTicket = Schemas['RealtimeTicket']
