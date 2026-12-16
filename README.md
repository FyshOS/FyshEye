# FyshEye

A system monitor for [FyshOS](https://fyshos.com) (and any other system), built with [Fyne](https://fyne.io).

![Overview](img/overview.png)

## Features

- **Overview** — CPU, memory, storage and network at a glance, with the top processes
- **Processes** — searchable, sortable process list, with Quit and Force Quit
- **Resources** — CPU, memory and network history graphs
- **Storage** — disk activity and usage for each volume

<p>
  <img src="img/processes.png" alt="Processes" width="32%">
  <img src="img/resources.png" alt="Resources" width="32%">
  <img src="img/storage.png" alt="Storage" width="32%">
</p>

## Running

You will need Go and the [Fyne prerequisites](https://docs.fyne.io/started/) for your system.

```sh
git clone https://github.com/FyshOS/FyshEye.git
cd FyshEye
go run .
```

