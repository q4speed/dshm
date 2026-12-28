import { expect } from '../../frontend/testkit/playwright.ts'

// Check the rendered geometry, including active theme and page overrides.
export async function expectActionButtons(buttons, labels) {
  await expect(buttons).toHaveText(labels)
  const boxes = await buttons.evaluateAll((nodes) =>
    nodes.map((node) => {
      const { left, right, top, height } = node.getBoundingClientRect()
      const { padding, fontSize, fontWeight, lineHeight, borderRadius } =
        node.ownerDocument.defaultView.getComputedStyle(node)
      const range = node.ownerDocument.createRange()
      range.selectNodeContents(node.querySelector('span') ?? node)
      const text = range.getBoundingClientRect()
      return {
        left,
        right,
        top,
        height,
        leftInset: text.left - left,
        rightInset: right - text.right,
        padding,
        fontSize,
        fontWeight,
        lineHeight,
        borderRadius,
      }
    }),
  )
  for (const [i, box] of boxes.entries()) {
    expect(box, labels[i]).toMatchObject({
      height: 36,
      padding: '7px 15px',
      fontSize: '14px',
      fontWeight: '500',
      lineHeight: '20px',
      borderRadius: '7px',
    })
    // Each side includes 15px padding and a 1px border, regardless of label width.
    expect(box.leftInset, labels[i]).toBeCloseTo(16, 0)
    expect(box.rightInset, labels[i]).toBeCloseTo(16, 0)
  }
  return boxes
}

export async function expectActionGroup(buttons, labels) {
  const boxes = await expectActionButtons(buttons, labels)
  for (let i = 1; i < boxes.length; i++) {
    expect(boxes[i].top).toBe(boxes[i - 1].top)
    expect(boxes[i].left - boxes[i - 1].right).toBeCloseTo(8, 1)
  }
}

export function expectDialogActions(dialog, labels) {
  return expectActionGroup(dialog.locator('.el-dialog__footer button'), labels)
}
