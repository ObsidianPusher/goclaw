import { Fragment } from 'react'
import { describe, expect, it } from 'vitest'
import { serializeClipboardText } from './clipboard'

describe('serializeClipboardText', () => {
  it('keeps plain strings unchanged', () => {
    expect(serializeClipboardText('810 产线分支')).toBe('810 产线分支')
  })

  it('extracts readable text from mixed React nodes', () => {
    const value = [
      <span key="a">基础多 mainId 实现</span>,
      '：',
      <strong key="b">计划绑定 recipe</strong>,
    ]

    expect(serializeClipboardText(value)).toBe('基础多 mainId 实现：计划绑定 recipe')
  })

  it('preserves line breaks for block elements', () => {
    const value = (
      <Fragment>
        <div>亚新科老线打印</div>
        <div>亚新科新线打印</div>
      </Fragment>
    )

    expect(serializeClipboardText(value)).toBe('亚新科老线打印\n亚新科新线打印')
  })

  it('falls back to readable object fields before JSON', () => {
    expect(serializeClipboardText({ label: 'checkout 仅保存数据，不校验' })).toBe('checkout 仅保存数据，不校验')
  })
})
