import { Component, type ReactNode } from "react"
import { TriangleAlert } from "lucide-react"

import { SectionTitle } from "@/site/site-shell"
import type { Translator } from "@/types"

/**
 * Keeps an error while rendering one part of the board inside that part: an
 * alert with a retry takes its place and the rest of the board stays. With an
 * `id` and `title` the alert keeps the section's heading and address, so
 * links to it still land there. A new `resetKey` (the data the part shows)
 * tries again by itself.
 */
export class SectionBoundary extends Component<
  {
    id?: string
    title?: string
    resetKey: unknown
    t: Translator
    children: ReactNode
  },
  { failed: boolean; resetKey: unknown }
> {
  state = { failed: false, resetKey: this.props.resetKey }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  static getDerivedStateFromProps(
    { resetKey }: { resetKey: unknown },
    state: { resetKey: unknown },
  ) {
    return resetKey === state.resetKey ? null : { failed: false, resetKey }
  }

  render() {
    const { id, title, t, children } = this.props
    if (!this.state.failed) return children
    const alert = (
      <div className="inline-alert" role="alert">
        <TriangleAlert aria-hidden="true" />
        <span>{t("error.section")}</span>
        <button
          type="button"
          className="pill-button"
          onClick={() => this.setState({ failed: false })}
        >
          {t("common.retry")}
        </button>
      </div>
    )
    if (!id || !title) return alert
    return (
      <section className="section" id={id} aria-labelledby={`${id}-failed`}>
        <SectionTitle id={`${id}-failed`} title={title} />
        {alert}
      </section>
    )
  }
}
