-- +goose Up
-- Adds the weighted multiple choice kind (TKP style): every option carries a
-- non-negative weight in payload.options[].weight, the chosen option scores
-- points * weight / max weight, and payload.lock_option_order keeps the
-- authored order even when the quiz shuffles options.
ALTER TABLE questions
    DROP CONSTRAINT IF EXISTS questions_kind_check,
    ADD CONSTRAINT questions_kind_check
        CHECK (kind IN ('mcq', 'multi_select', 'true_false', 'short_answer', 'essay', 'weighted_mcq'));

-- +goose Down
-- Quizzes and attempts may still refer to weighted questions, so they are not
-- deleted: each becomes a plain mcq whose correct option is its first
-- highest-weight option, without the weights and the order lock. Responses
-- keep their option_id, which stays valid for an mcq.
UPDATE questions AS q
SET kind = 'mcq',
    payload = jsonb_build_object(
        'options', (
            SELECT jsonb_agg(o - 'weight' ORDER BY ord)
            FROM jsonb_array_elements(q.payload -> 'options') WITH ORDINALITY AS t(o, ord)
        ),
        'correct_option_id', (
            SELECT o ->> 'id'
            FROM jsonb_array_elements(q.payload -> 'options') WITH ORDINALITY AS t(o, ord)
            ORDER BY COALESCE((o ->> 'weight')::numeric, 0) DESC, ord
            LIMIT 1
        )
    ) || CASE
        WHEN q.payload ? 'explanation' THEN jsonb_build_object('explanation', q.payload -> 'explanation')
        ELSE '{}'::jsonb
    END,
    updated_at = NOW()
WHERE q.kind = 'weighted_mcq';

ALTER TABLE questions
    DROP CONSTRAINT IF EXISTS questions_kind_check,
    ADD CONSTRAINT questions_kind_check
        CHECK (kind IN ('mcq', 'multi_select', 'true_false', 'short_answer', 'essay'));
