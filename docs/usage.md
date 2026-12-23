# Build a form in Studio

The form builder is in the menu under **Communication**. You need the right
**Manage forms** and rights on the objects in the folder `/forms`. Your
developer sets up the [destinations](project.md) first.

![Form builder with a tour feedback form, rules and preview](images/form-builder.png)

## Create a form

1. Open **Form builder**. On the first visit, choose **Install**. This creates the object class for forms and needs the right to manage classes.
2. Enter a title. The key follows from it and stays the same after the first save.
3. Choose a **Destination**. It decides what happens with a submission. You cannot see or change the recipients here.
4. Select **Add field**, choose the type and enter a label. The key names the value in mails and objects.
5. Change the order with the drag handle or the arrows.
6. **Save draft** keeps your work private. **Publish** makes this version visible to visitors.

The preview comes from the server. It shows the form as visitors get it and
explains mistakes with the number of the field.

## Rules

Open **Help and rules** below a field.

| Rule | Field types |
|---|---|
| Minimum and maximum length | Text, multi-line text, email, phone, web address |
| Smallest and largest number | Number |
| Format and regular expression | Like length |
| Checks from your project | All except checkboxes |

Choose a ready format such as **Swiss postcode**, or enter your own regular
expression. It must match the whole value. Enter your own message and
test the expression with **Try a value**. The server uses
[RE2](https://github.com/google/re2/wiki/Syntax), which has no lookahead and
always answers fast. An invalid expression cannot be saved.

Visitors see the message while they fill in the form. The server checks every
rule again.

## Show the form on a page

If your project uses the [form brick](brick.md), add the brick **Form** to a
page and choose the form in its settings. Publish the form first.

![Public page with the form, a star rating and a message](images/form-page.png)

## Work with saved forms

Forms are normal objects. In the object tree under `/forms` you find versions,
rights and the option to unpublish. The builder never deletes a form.

- If someone else saved the form in the meantime, the builder does not overwrite it. Open the form again.
- An unpublished form disappears from its pages. The rest of the page stays.
- **Definition (JSON)** lets you copy fields into another form or project.

A form has 1 to 64 fields. Do not ask for sensitive information that you do
not need.
