// Where focus goes after public pages swap within this document. The swap
// removes the link that was followed, and a browser announces and refocuses
// nothing by itself the way it does when a document loads.

/** Marks an element focused here; src/site/site.css draws no ring on it. */
const MARKER = "data-page-focus"

/** The element an address's fragment names, if the page shown has it. */
export function fragmentTarget(hash: string): HTMLElement | null {
  let id = hash.slice(1)
  try {
    id = decodeURIComponent(id)
  } catch {
    // A stray percent sign stands for itself.
  }
  return id ? document.getElementById(id) : null
}

/**
 * Focuses an element without scrolling. What it needs for that lasts until
 * focus leaves it, so a later click on its empty space does not focus it.
 */
function takeFocus(target: HTMLElement): boolean {
  const lent: string[] = []
  const lend = (name: string, value: string) => {
    if (target.hasAttribute(name)) return
    target.setAttribute(name, value)
    lent.push(name)
  }
  const restore = () => {
    for (const name of lent) target.removeAttribute(name)
  }
  if (target.tabIndex < 0) {
    lend("tabindex", "-1")
    lend(MARKER, "")
  }
  // The page's title is what a screen reader reads when a document loads.
  if (target.matches("main:not([aria-labelledby])"))
    lend("aria-label", document.title)

  target.focus({ preventScroll: true })
  if (document.activeElement !== target) {
    restore()
    return false
  }
  const onBlur = () => {
    // Switching windows blurs the element but keeps it the active one.
    if (document.activeElement === target) return
    target.removeEventListener("blur", onBlur)
    restore()
  }
  target.addEventListener("blur", onBlur)
  return true
}

/**
 * Moves focus into the page just shown: to the fragment's target, or to the
 * page's main content, named by the page's title. Focus the page has already
 * placed, such as in a dialog it opened, stays.
 */
export function focusPage(hash: string) {
  const active = document.activeElement
  if (active && active !== document.body) return
  const target = fragmentTarget(hash)
  if (target && takeFocus(target)) return
  const main = document.querySelector("main")
  if (main) takeFocus(main)
}
