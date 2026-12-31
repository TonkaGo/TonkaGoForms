# Build a form in Studio

The form builder is in the menu under **Communication**. You need the right
**Manage forms** and rights on the objects in the folder `/forms`.

![Form builder with the list of forms, the fields and the preview](images/form-builder.png)

On the left are all forms, in the middle the structure of the open form, on the
right the preview. The buttons to save are at the bottom, as everywhere in Studio.

## Create a form

1. Open **Form builder**.
2. Select **New form** and enter a title. The key follows from it and stays the same after the first save.
3. Select **Add field**, choose the type and enter a label. The key names the value in e-mails and submissions.
4. Open **After sending** and choose at least one step.
5. **Save draft** keeps your work private. **Publish** makes this version visible to visitors.

The first save creates the object class `FormDefinition`, in which the CMS stores
the forms. The class `FormEntry` for submissions follows with the first form that
saves them without an own object class. Both need the right to manage classes, so
an administrator saves the first form. The builder tells other users when a class
is missing or from an older version.

Change the order with the drag handle or the arrows. Click a field in the
preview to open its settings. Ctrl+S saves a draft, **Discard** returns to the
last saved version.

The preview comes from the server and shows the form as visitors get it. If
something is wrong, it names the field and the reason.

## Offer choices

A selection list, a single choice and a multiple choice have one row per
option. **Text** is what visitors see. **Key** is what the form saves, for
example `half` for "Half board". Without a key the form saves the text.

- **Add option** or Enter adds a row, the arrows change the order.
- Paste a list with one option per line to add them all.
- The key stays when you change the text after saving. Change a key only if no saved submission or action uses it.

## Place fields side by side

Choose a **Width** for each field: 1/4, 1/3, 1/2, 2/3, 3/4 or 1/1. Fields share
a row as long as they fit. Two fields with 1/2 stand next to each other, the
third starts a new row.

On a narrow form every field gets its own row. **Fields share a row from** in
the form settings sets this limit. The width of the form counts, not the
window. A form in a narrow column therefore stacks on a large screen too.
Check it with **Desktop**, **Tablet** and **Phone** above the preview.

## After sending

![Steps after sending: save, e-mail, message and next page](images/form-after.png)

| Setting | What happens |
|---|---|
| Save submissions in the CMS | Each submission becomes an object. |
| Folder of the submissions | Where the objects are created. Choose an object folder or enter a path such as `/requests/contact`. If empty, they go to `/form-entries`, in a folder for this form. |
| Object class | Saves the submission in a class of your project instead, see below. |
| Send an e-mail | Sends the chosen e-mail document. Drag it from the tree onto the field or select it. Enter up to 10 recipients or leave the field empty to use the address of the document. |
| Send the visitor a confirmation | Off by default. Sends another e-mail document to the address that the visitor entered, see below. |
| Action of the project | Runs a step that your [developer set up](project.md#actions). |
| Message after sending | Appears above the form. |
| Or continue on this page | Opens another page of your website. Drag it from the tree onto the field or select it. The address follows when the page moves. Visitors see the message instead while the page is not published. |

To publish a form, choose a place for the submission: the CMS, an e-mail or an
action of the project.

**E-mail:** Create an e-mail document first. Its placeholder `all_fields` shows
all answers, a field key such as `name` shows one. A reply goes to the first
e-mail field of the form. If there are several, choose one under **Replies go to**. If the e-mail cannot be sent, the visitor sees an
error above the form instead of your message and keeps the input. The failed
e-mail is in the e-mail log. If you also save submissions, the entry is saved anyway. A visitor
who tries again then creates a second entry.

**Saved submissions:** Everyone who may view their folder can read them. Check
the rights of this folder before you publish the form. The CMS never deletes
submissions by itself. Delete them when you no longer need them.

- You need the right to create objects in the chosen folder. A missing folder is created with the first submission.
- The form keeps the path. If you rename or move the folder, choose it again. Until then new submissions go to a new folder at the old path.
- Another folder applies to new submissions only. Saved ones stay where they are.

**Confirmation to the visitor:** A visitor receives an e-mail only if you switch this
on. Choose the e-mail field with the address and an e-mail document for visitors. Do
not use the document for your office: its CC and BCC would receive every confirmation
too. If the visitor leaves the field empty, no confirmation is sent. If it cannot be
sent, the visitor still sees your message, because the submission has arrived. The
e-mail log shows the error.

> Anyone can enter the address of somebody else. Protect the form with a
> [CAPTCHA](#set-up-a-captcha), and write a fixed text instead of repeating the answers
> with `all_fields`. Otherwise strangers can send their own texts through your website.

**Own object class:** Choose **Create class from this form** to get a class with a
matching field for each form field, already assigned. Or create a class with the
fields you want yourself and choose it under **Object class**. Each form field now has **Save in object field**. The list shows
only object fields of a suitable type that no other form field uses. Fields whose
key equals the name of an object field are matched at once.

| Form field | Object field |
|---|---|
| Text | Input, textarea, first name, last name |
| Multi-line text | Textarea |
| Email | Email, input, textarea |
| Phone, web address, own field types | Input, textarea |
| Number, date, time, date and time, checkbox | The same type |
| Selection list, single choice | Select, gender, input, textarea |
| Multiple choice | Multiselect |

- For a select, gender or multiselect field the keys of the options must exist in the object field too.
- A form field without an object field is not saved. The builder shows how many there are.
- If the object field is required, the form field is required too and the switch is fixed. After you choose another object field, your own choice applies again.
- **Add missing fields to the class** appears when form fields have no object field or options are missing. It adds them to the chosen class and assigns them. Existing fields and saved objects stay as they are.
- New object fields are not required, the form checks required fields itself. Set **Required** in the class if editors must fill them too.
- Both buttons need the right to manage classes. The class changes at once, save the form to use it.
- The object is not published and lies in the folder of the submissions. Required object fields are checked when you publish it.
- A translatable object field gets the value in the language of the page.
- If someone removes a used object field from the class, the form shows an error and saves nothing. The server log then tells you to open the form in the builder.

> Everyone who may publish objects in `/forms` decides where submissions go,
> including the recipients and the folder. Give this right only to people you trust with the answers.

## Translate a form

One form is enough for all languages. Choose the language at the bottom of the
builder, as in the object editor. Texts with the language code belong to it:
labels, placeholders, help texts, options, button text and messages. The
**e-mail document** and the page after sending can differ too. Type, key, width
and rules of a field apply to every language.

![The same form in German, with the texts of a selection list](images/form-languages.png)

- Switch off **Multilingual form** under **Form settings** if a form needs no translations. The language choice disappears and every page shows the texts of the default language. Texts you already translated stay stored.
- An empty text shows the default language of the website. The input shows it in grey.
- Languages with a fallback in the settings use its texts first.
- The text of an [option](#offer-choices) is translated, its key is the same in every language.
- The object stores the button text, the message, the page and the e-mail documents in translatable fields. The texts of the form fields are part of the field list. Edit both in the builder.
- Drafts, versions and **Publish** include all languages.

Texts without a translation in the form appear under **Translations**, domain
`forms`, after saving. A translation there applies to all forms with the same
text. A label can also be a key such as `contact.company`.

## Rules

Open **Help and rules** in a field.

| Rule | Field types |
|---|---|
| Minimum and maximum length | Text, multi-line text, email, phone, web address |
| Smallest and largest number | Number |
| Format and regular expression | Like length |
| Checks from your project | All except checkboxes |

Choose a ready format or enter your own regular
expression. It must match the whole value. Enter your own message and
test the expression with **Try a value**. The server uses
[RE2](https://github.com/google/re2/wiki/Syntax), which has no lookahead and
always answers fast. An invalid expression cannot be saved. Ready formats are postcodes,
email address, phone number, web address, IBAN, Swiss social security number,
digits and letters. They check only the format, not the check digits. For a single
address or number the field types **Email**, **Phone** and **Web address** already
check it without a format.

Visitors see the message while they fill in the form. The server checks every
rule again.

## Set up a CAPTCHA

Open **Form settings**, switch on **Protect with CAPTCHA** and select
**Set up CAPTCHA**. You need the right to change system settings. The provider
applies to all forms, each form has its own switch.

![CAPTCHA settings with the provider and its keys](images/form-captcha.png)

1. Create a key for your domain at the provider.
2. Choose the provider and enter the site key and the secret key.
3. Save and publish the form.
4. Send the form once on your website. Only this proves that both keys are right.

| Provider | Visitors see |
|---|---|
| Cloudflare Turnstile | A small box, usually without a task |
| Google reCAPTCHA v3 | Nothing except a badge. Google returns a score, forms below your limit are refused. |
| Google reCAPTCHA v2 | A checkbox, sometimes a picture task |
| hCaptcha | A checkbox, sometimes a picture task |

When you save, only Cloudflare reports a wrong secret key. Google and hCaptcha
do so with the first real submission.

The secret key is stored encrypted and never shown again. If the server sets the
CAPTCHA with `TONKAGO_CAPTCHA_*`, you cannot change it here. The provider receives
data of your visitors, so mention it in your privacy policy. Without a CAPTCHA,
forms are still protected by a hidden field, a minimum time and a rate limit.

## Show the form on a page

If your project uses the [form brick](brick.md), add the brick **Form** to a
page and choose the form in its settings. Publish the form first.

![Public page with the form, a star rating and a message](images/form-page.png)

## Delete, copy and restore

- The bin next to a form in the list moves it to the trash after a question. A form that a page still uses is not deleted. Remove it from the page first.
- Submissions stay when you delete a form.
- Forms are normal objects. In the object tree under `/forms` you find versions, rights and the option to unpublish. An unpublished form disappears from its pages, the rest of the page stays.
- **Definition (JSON)** lets you copy fields and widths into another form or project.
- If someone else saved the form in the meantime, the builder does not overwrite it. Open the form again.

A form has 1 to 64 fields. Do not ask for sensitive information that you do
not need.
