## 2026.12.4-beta

- A form of an older version can be saved again when the former fields were removed from its class. Before, the builder answered "The server could not finish the request."

## 2026.12.3

- Selects and the search of the form builder use the components of the Studio. The path of the form is hidden when there is little room.

## 2026.12.2

- The button text, the message and the page after sending and both e-mail documents are now translatable fields of the form object. Before, the other languages were stored as JSON in one field. The core now checks the e-mail document of each language directly. All other settings stay the same for every language, the builder looks as before.
- Existing forms work unchanged and move to the new fields when you save them. The class gets six new fields, so someone with the right to manage classes has to save a form first. See [Upgrade](README.md#upgrade).
- New installations show the settings of the form object in groups.

## 2026.12.1

- **Send the visitor a confirmation** sends an e-mail document of its own to the address from an e-mail field. It is off by default: visitors receive nothing unless you switch it on. With several e-mail fields you choose the one to use.
- **Replies go to** chooses the e-mail field for answers when a form has several. Before, it was always the first one.
- The class of the forms gets three new fields. Someone with the right to manage classes has to save a form once after the update.

## 2026.12.0

First stable version, together with Core and Studio 2026.12.0, which it needs.

- [Versions](https://github.com/TonkaGo/TonkaGoCore/blob/main/docs/versions.md) now name the year and the month of a release. In `go.mod` this version is `v1.202612.0`.

## v1.0.0-rc.8

Needs Core v1.0.0-rc.9 and Studio v1.0.0-rc.4 or later.

- The folder of the submissions uses the reference field of the Studio, like the e-mail and the page: drop a folder from the tree, select it or type a path. The separate button is gone. Saved forms stay as they are.
- The object class, the action and the width in the settings use the dropdown of the Studio.

## v1.0.0-rc.7

Needs Core v1.0.0-rc.9 or later.

- The builder no longer has an **Install** step. Saving a form creates the object class for forms, or adds the fields of a new version. The class for submissions is created only when a form saves them without an own object class. Both need the right to manage classes. Classes that exist already stay.
- Rights on the folder `/forms` are enough to create a form once the folder exists. Before, this also needed the right to create objects at the top level.

## v1.0.0-rc.6

Needs Core v1.0.0-rc.9 or later.

- **Open the builder once after the update and select Install**, the form class has a new field.
- Choose the object folder in which a form saves its submissions. Without one they go to `/form-entries/<key of the form>` as before. The user needs the right to create objects in the folder.

## v1.0.0-rc.5

Needs Core v1.0.0-rc.9 or later.

- The builder creates an object class from the form: one field of the matching type for each form field, already assigned. It also adds missing fields and options to a class that is in use. Existing fields and saved objects stay as they are. Both need the right to manage classes. A class with its own layout can be extended with Core v1.0.0-rc.11 or later. With an older one the builder refers to the class editor.

## v1.0.0-rc.4

Needs Core v1.0.0-rc.9 or later. Core v1.0.0-rc.10 also fills placeholders in the text fields of e-mail templates.

- **Open the builder once after the update and select Install**, the form class has two new fields.
- A form can save submissions in an object class of your project. Each form field names its object field, only suitable types are offered. A required object field makes the form field required too.
- **Multilingual form** can be switched off. The builder then hides the language choice, the translations stay stored.
- New formats: email address, phone number, web address, IBAN, Swiss social security number, letters and digits.
- The preview tells how the CAPTCHA appears on the website.
- A failed e-mail no longer shows the success message. The visitor gets the form back with the input and an error, also when submissions are saved in the CMS. The same applies to a form whose e-mail document has to be chosen again after the update to v1.0.0-rc.3. The entry is still saved. Actions that a project runs with `d.After` do not run then.
- New `forms.Handle(c, d)` for own controllers: shows the form again with a message when a step fails. **Replace `c.Handle(d)`**, otherwise a failed e-mail leads to an error page.

## v1.0.0-rc.3

- **Action needed for forms that send an e-mail:** open the form in the builder, choose the e-mail document again and publish. Until then the form sends no e-mail and the log names it.
- Security: the e-mail documents (the default one and every per-language one) are stored as a checked relation. The core verifies on every save, also in the object editor and in imports, that the user may view each; a form honours only e-mail documents from that checked set.
- Built and tested with Core v1.0.0-rc.9 and Studio v1.0.0-rc.2; the manifest declares `min_core` and `min_studio`.

## v1.0.0-rc.2

Needs Core v1.0.0-rc.8 and Studio commit `e5641c2` or later.

- One form serves all languages. Choose the language at the bottom of the builder and enter its labels, options, texts, e-mail document and page after sending. Empty texts show the default language. Open the builder once after the update and select **Install**, the form class has a new field.
- The language switcher is the one of the object editor, and each text shows its language code. An older Studio shows a plain selection list.
- Saving registers texts without a translation under **Translations** in the domain `forms`. Existing translations in `messages` still apply.
- `Load` returns the form in the language of the page when it gets the context of a controller.
- The e-mail document and the page after sending use the reference field of the Studio: drag them from the tree or select them. Only the matching type is accepted. The page is saved as a reference, so its address stays right when it moves. Paths from before still work.
- Each option of a list, single choice or multiple choice has its own row with a key and a translatable text. In the definition an option is a text or `{"value": "ms", "label": "Ms"}`. Existing options keep working.
- The CAPTCHA of a form and its setup are under **Form settings**. The bar at the top of the builder is gone.

## v1.0.0-rc.1

Release candidate for 1.0, built and tested with Core v1.0.0-rc.1. No changes to the behaviour since the previous version.

## v0.3.0-beta.1

Built and tested with Core v0.3.0-beta.1. Core, Skeleton and all bundles share this version number. No changes to the behaviour since the previous version.

