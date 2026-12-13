import { mergeAttributes, Node, ReactNodeViewRenderer } from '@tiptap/react'
import { CourseMediaImageView } from './CourseMediaImageView.tsx'
import { isSafeCourseMediaSrc } from './imageUpload.ts'

/**
 * Safe inline course media image node for Tiptap.
 * Only accepts and serializes server-hosted `/api/v1/course-media/{uuid}.{png|jpg|webp}`
 * URLs matching backend `platform/sanitize.HTML` rules.
 */
export const CourseMediaImage = Node.create({
  name: 'courseMediaImage',
  group: 'block',
  atom: true,
  draggable: true,
  selectable: true,

  addAttributes() {
    return {
      src: {
        default: null,
      },
      alt: {
        default: '',
      },
    }
  },

  parseHTML() {
    return [
      {
        tag: 'img[src]',
        getAttrs: (element) => {
          if (!(element instanceof HTMLElement)) {
            return false
          }
          const src = element.getAttribute('src')
          if (!isSafeCourseMediaSrc(src)) {
            return false
          }
          return {
            src,
            alt: element.getAttribute('alt') ?? '',
          }
        },
      },
    ]
  },

  renderHTML({ HTMLAttributes }) {
    const src: unknown = HTMLAttributes['src']
    if (!isSafeCourseMediaSrc(src)) {
      return ['span']
    }
    const alt: unknown = HTMLAttributes['alt']
    return [
      'img',
      mergeAttributes({
        src,
        ...(typeof alt === 'string' && alt !== '' ? { alt } : {}),
      }),
    ]
  },

  addNodeView() {
    return ReactNodeViewRenderer(CourseMediaImageView)
  },
})
