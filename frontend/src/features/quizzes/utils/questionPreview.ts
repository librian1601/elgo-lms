import type { AnswerPayload, AttemptQuestion, Question } from '../types.ts'
import { maxOptionWeight } from './weightedOptions.ts'

export type PreviewEvaluationStatus = 'unanswered' | 'correct' | 'partial' | 'incorrect' | 'manual'

export interface PreviewEvaluation {
  readonly status: PreviewEvaluationStatus
  readonly earnedPoints: number
  readonly maxPoints: number
}

function round2(value: number): number {
  return Math.round(value * 100) / 100
}

function squashWhitespace(input: string): string {
  return input.trim().replace(/\s+/g, ' ')
}

function hasAnswer(answer: AnswerPayload | undefined): boolean {
  if (answer === undefined) {
    return false
  }
  if (answer.option_id !== undefined && answer.option_id !== '') {
    return true
  }
  if (answer.option_ids !== undefined && answer.option_ids.length > 0) {
    return true
  }
  if (answer.value !== undefined) {
    return true
  }
  return answer.text !== undefined && answer.text.trim() !== ''
}

/** Projects a bank Question into the AttemptQuestion shape consumed by exam controls. */
export function toPreviewAttemptQuestion(question: Question): AttemptQuestion {
  return {
    question_id: question.id,
    kind: question.kind,
    prompt: question.prompt,
    points: question.default_points,
    // Exam controls get the options as a student does, without weights.
    ...(question.payload.options !== undefined
      ? { options: question.payload.options.map((option) => ({ id: option.id, text: option.text })) }
      : {}),
    ...(question.payload.guidance !== undefined ? { guidance: question.payload.guidance } : {}),
    answer_key: question.payload,
    page_number: 1,
  }
}

/**
 * Evaluates a teacher's local test response on the exam-style preview screen,
 * mirroring backend `modules/quiz/grader.go` rules without writing to the server.
 */
export function evaluatePreviewAnswer(
  question: Question,
  answer: AnswerPayload | undefined,
): PreviewEvaluation {
  const maxPoints = question.default_points
  if (!hasAnswer(answer)) {
    return { status: 'unanswered', earnedPoints: 0, maxPoints }
  }

  const key = question.payload
  switch (question.kind) {
    case 'mcq': {
      const ok =
        answer?.option_id !== undefined &&
        key.correct_option_id !== undefined &&
        answer.option_id === key.correct_option_id
      return { status: ok ? 'correct' : 'incorrect', earnedPoints: ok ? maxPoints : 0, maxPoints }
    }

    case 'multi_select': {
      const expected = new Set(key.correct_option_ids ?? [])
      if (expected.size === 0) {
        return { status: 'incorrect', earnedPoints: 0, maxPoints }
      }
      const chosen = new Set(answer?.option_ids ?? [])
      let hits = 0
      let wrongs = 0
      for (const id of chosen) {
        if (expected.has(id)) {
          hits += 1
        } else {
          wrongs += 1
        }
      }
      const exact = hits === expected.size && wrongs === 0
      if (exact) {
        return { status: 'correct', earnedPoints: maxPoints, maxPoints }
      }
      if (key.scoring === 'partial') {
        const fraction = Math.max(0, (hits - wrongs) / expected.size)
        const earned = round2(maxPoints * fraction)
        return {
          status: earned > 0 ? 'partial' : 'incorrect',
          earnedPoints: earned,
          maxPoints,
        }
      }
      return { status: 'incorrect', earnedPoints: 0, maxPoints }
    }

    case 'true_false': {
      const ok =
        answer?.value !== undefined &&
        key.correct_answer !== undefined &&
        answer.value === key.correct_answer
      return { status: ok ? 'correct' : 'incorrect', earnedPoints: ok ? maxPoints : 0, maxPoints }
    }

    case 'short_answer': {
      const raw = squashWhitespace(answer?.text ?? '')
      const caseSensitive = key.case_sensitive === true
      const ok = (key.accepted_answers ?? []).some((accepted) => {
        const clean = squashWhitespace(accepted)
        return caseSensitive ? raw === clean : raw.toLowerCase() === clean.toLowerCase()
      })
      return { status: ok ? 'correct' : 'incorrect', earnedPoints: ok ? maxPoints : 0, maxPoints }
    }

    case 'weighted_mcq': {
      const options = key.options ?? []
      const highest = maxOptionWeight(options)
      const chosen = options.find((option) => option.id === answer?.option_id)
      if (chosen?.weight === undefined || highest <= 0) {
        return { status: 'incorrect', earnedPoints: 0, maxPoints }
      }
      const earned = round2((maxPoints * chosen.weight) / highest)
      if (chosen.weight >= highest) {
        return { status: 'correct', earnedPoints: earned, maxPoints }
      }
      return { status: earned > 0 ? 'partial' : 'incorrect', earnedPoints: earned, maxPoints }
    }

    case 'essay':
      return { status: 'manual', earnedPoints: 0, maxPoints }
  }
}
