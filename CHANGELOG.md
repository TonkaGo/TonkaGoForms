## Unreleased

- One form serves all languages. Choose the language at the bottom of the builder and enter its labels, options, texts, e-mail document and page after sending. Empty texts show the default language. Open the builder once after the update and select **Install**, the form class has a new field.
- The language switcher is the one of the object editor, and each text shows its language code. An older Studio shows a plain selection list.
- Saving registers texts without a translation under **Translations** in the domain `forms`. Existing translations in `messages` still apply. This needs the Core version with `bundle.TranslationHost`.
- `Load` returns the form in the language of the page when it gets the context of a controller.
- **Choose e-mail document** offers only e-mail documents. This needs a Studio that filters the element selector by type. With an older Studio every document can still be picked, and saving refuses the wrong type as before.
- The CAPTCHA of a form and its setup are under **Form settings**. The bar at the top of the builder is gone.

## v1.0.0-rc.1

Release candidate for 1.0, built and tested with Core v1.0.0-rc.1. No changes to the behaviour since the previous version.

## v0.3.0-beta.1

Built and tested with Core v0.3.0-beta.1. Core, Skeleton and all bundles share this version number. No changes to the behaviour since the previous version.

