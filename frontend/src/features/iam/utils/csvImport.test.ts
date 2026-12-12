import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { UserImportResultRow } from '../../../api/types.ts'
import {
  buildImportReportCsv,
  buildImportTemplateCsv,
  escapeCsvField,
  isUserImportExecuteResponse,
  isUserImportPreviewResponse,
  MAX_IMPORT_FILE_BYTES,
  safeCsvCell,
  validateCsvUploadFile,
} from './csvImport.ts'

describe('safeCsvCell and escapeCsvField', () => {
  it('neutralizes formula prefixes including after leading spaces', () => {
    const cases: readonly (readonly [string, string])[] = [
      ['', ''],
      ['Budi Santoso', 'Budi Santoso'],
      ['a=1', 'a=1'],
      ['=HYPERLINK("http://evil")', `'=HYPERLINK("http://evil")`],
      ['+1+1', `'+1+1`],
      ['-2+3', `'-2+3`],
      ['@SUM(A1:A2)', `'@SUM(A1:A2)`],
      ['\t=1+1', `'\t=1+1`],
      ['\r=1+1', `'\r=1+1`],
      ['  =CMD()', `'  =CMD()`],
    ]
    for (const [input, want] of cases) {
      assert.equal(safeCsvCell(input), want)
    }
  })

  it('quotes cells with commas, quotes, or newlines after neutralizing formulas', () => {
    assert.equal(escapeCsvField('=CMD("calc")'), `"'=CMD(""calc"")"`)
    assert.equal(escapeCsvField('Santoso, Budi'), '"Santoso, Budi"')
    assert.equal(escapeCsvField('plain'), 'plain')
  })
})

describe('buildImportTemplateCsv and buildImportReportCsv', () => {
  it('builds a UTF-8 BOM template with the canonical headers including optional cohort', () => {
    const template = buildImportTemplateCsv()
    assert.ok(template.startsWith('\uFEFF'))
    const lines = template.slice(1).trim().split('\r\n')
    assert.equal(lines[0], 'username,firstname,lastname,email,password,role,cohort')
    assert.equal(lines.length, 3)
  })

  it('builds a formula-safe report CSV including one-time generated passwords', () => {
    const rows: readonly UserImportResultRow[] = [
      {
        row_number: 2,
        username: 'budi',
        first_name: '=CMD()',
        last_name: '+Santoso',
        email: 'budi@example.edu',
        role: 'student',
        cohort: '-2026',
        status: 'created',
        user_id: '01900000-0000-7000-8000-000000000001',
        password_generated: true,
        generated_password: 'A2b3C4d5E6f7G8h9',
      },
      {
        row_number: 3,
        username: 'bad',
        first_name: '@Risk',
        last_name: 'Row, Two',
        email: 'bad',
        role: 'system_admin',
        status: 'failed',
        password_generated: false,
        error_code: 'forbidden_role',
        message: 'only system_admin allowed',
      },
    ]

    const csv = buildImportReportCsv(rows)
    assert.ok(csv.startsWith('\uFEFF'))
    const lines = csv.slice(1).trim().split('\r\n')
    assert.equal(lines.length, 3)
    assert.equal(
      lines[1],
      `2,budi,'=CMD(),'+Santoso,budi@example.edu,student,'-2026,created,A2b3C4d5E6f7G8h9,,`,
    )
    assert.equal(
      lines[2],
      `3,bad,'@Risk,"Row, Two",bad,system_admin,,failed,,forbidden_role,only system_admin allowed`,
    )
  })
})

describe('validateCsvUploadFile', () => {
  it('accepts valid .csv files and rejects invalid types, empty, or oversize files', () => {
    assert.equal(
      validateCsvUploadFile({ name: 'students.csv', size: 1024, type: 'text/csv' }),
      null,
    )
    assert.equal(
      validateCsvUploadFile({ name: 'STUDENTS.CSV', size: 512, type: '' }),
      null,
    )
    assert.equal(
      validateCsvUploadFile({ name: 'roster.xlsx', size: 1024, type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }),
      'invalid_type',
    )
    assert.equal(
      validateCsvUploadFile({ name: 'empty.csv', size: 0, type: 'text/csv' }),
      'empty',
    )
    assert.equal(
      validateCsvUploadFile({ name: 'huge.csv', size: MAX_IMPORT_FILE_BYTES + 1, type: 'text/csv' }),
      'too_large',
    )
  })
})

describe('user import runtime type guards', () => {
  it('validates preview and execute responses strictly', () => {
    assert.equal(
      isUserImportPreviewResponse({
        total_rows: 1,
        valid_rows: 1,
        error_rows: 0,
        rows: [
          {
            row_number: 2,
            username: 'ani',
            first_name: 'Ani',
            last_name: 'Wijaya',
            email: 'ani@example.edu',
            role: 'student',
            will_generate_password: true,
            status: 'valid',
          },
        ],
      }),
      true,
    )
    assert.equal(
      isUserImportPreviewResponse({
        total_rows: 1,
        valid_rows: 0,
        error_rows: 1,
        rows: [{ row_number: 2, status: 'bogus' }],
      }),
      false,
    )
    assert.equal(
      isUserImportExecuteResponse({
        total_rows: 1,
        created_rows: 1,
        skipped_rows: 0,
        failed_rows: 0,
        rows: [
          {
            row_number: 2,
            username: 'ani',
            first_name: 'Ani',
            last_name: 'Wijaya',
            email: 'ani@example.edu',
            role: 'student',
            status: 'created',
            user_id: '01900000-0000-7000-8000-000000000001',
            password_generated: true,
            generated_password: 'A2b3C4d5E6f7G8h9',
          },
        ],
        report_csv: '\uFEFFrow_number,...',
      }),
      true,
    )
    assert.equal(isUserImportExecuteResponse({ total_rows: 1 }), false)
  })
})
