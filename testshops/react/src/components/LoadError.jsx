import { Component } from 'react'

// LoadError shows a message when a page's data could not be loaded (data.js), instead of "wird geladen" forever.
export default class LoadError extends Component {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  render() {
    if (this.state.failed) {
      return <p role="alert">Der Inhalt konnte nicht geladen werden. Bitte laden Sie die Seite neu.</p>
    }
    return this.props.children
  }
}
