# Form brick

The bundle does not install a brick. It has a template that you copy into your
project and change as you like.

![Choose a form in the settings of the brick](images/form-brick.png)

1. Copy [`examples/form-brick`](https://github.com/TonkaGo/TonkaGoForms/tree/main/examples/form-brick) to `bricks/form` in your project. The folder has the name of the `key` in `brick.json`.
2. Make sure your image contains the folder in `TONKAGO_BRICKS_DIR`. In the Dockerfile of the Skeleton, add `COPY bricks/ ./bricks/` after the line that adds the starter bricks.
3. Register the controller. `"form"` first names the brick, then its setting:

   ```go
   tonkago.WithBundle(builder),
   tonkago.WithBrickController("form", builder.Brick("form")),
   ```

4. Rebuild and restart. Add the brick to a page and choose a published form in its settings. The list shows the titles of all forms you may view.

The controller shows the form, checks submissions and hands them to the
[steps after sending](usage.md#after-sending). Several forms on one page work side by side.

## Change the layout

`render.html` prints the whole form with `{{ .Form.Render }}`, including the
widths that editors choose. `form.css` limits the form to 40rem. Change colors
and spacing there. For a layout that the builder cannot do, place the parts:

```html
{{ if not .Action.Unavailable }}
{{ .Form.Start }}
  <div class="contact-details">
    {{ .Form.Field "name" }}
    {{ .Form.Field "email" }}
  </div>
  {{ .Form.Field "message" }}
{{ .Form.Submit }}
{{ .Form.End }}
{{ end }}
```

This fits a brick for one certain form, because editors can rename fields.
`{{ .Form.Parts "email" }}` splits a field further, see
[Core forms](https://tonkago.github.io/TonkaGoDocs/Core/forms/#design).

`.Action.Unavailable` is true when no published form is chosen. The template
shows a hint in the editor then. Visitors see nothing.

A form in a snippet is not shown, because submissions belong to a brick of the page.
