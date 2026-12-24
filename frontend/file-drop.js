const drivePanel = document.getElementById("drivePanel");
const fileDropZone = document.getElementById("fileDropZone");
const fileDropHints = drivePanel.querySelectorAll(".file-drop-active");

const isFileDrag = (event) => Boolean(event.dataTransfer?.types.includes("Files"));

function setDropTarget(active) {
  if (active) {
    const text = `Drop a file to upload it to "${currentFolderTitle.textContent.trim()}"`;
    fileDropHints.forEach((hint) => {
      hint.textContent = text;
    });
  }
  drivePanel.classList.toggle("is-drop-target", active);
}

function handleFileDrop(event) {
  if (!isFileDrag(event)) return;
  setDropTarget(false);

  const { files, items } = event.dataTransfer;
  if (uploadFileBtn.disabled) {
    showAlert("warning", "Upload in Progress", "Wait for the current upload to finish, then try again.");
  } else if (files.length !== 1) {
    showAlert("warning", "One File at a Time", "Drop a single file to upload it.");
  } else if (items[0]?.webkitGetAsEntry()?.isDirectory) {
    showAlert("warning", "Folders Cannot Be Uploaded", "Drop a single file instead of a folder.");
  } else {
    uploadFile(files[0]);
  }
}

function initFileDrop() {
  fileDropZone.addEventListener("click", () => uploadFileBtn.click());
  document.getElementById("emptyUploadFileBtn").addEventListener("click", () => uploadFileBtn.click());
  document.getElementById("emptyCreateFolderBtn").addEventListener("click", () => openCreateFolderBtn.click());

  document.addEventListener("dragover", (event) => {
    if (!isFileDrag(event)) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = drivePanel.contains(event.target) ? "copy" : "none";
  });
  document.addEventListener("drop", (event) => {
    if (isFileDrag(event)) event.preventDefault();
  });

  drivePanel.addEventListener("dragenter", (event) => {
    if (isFileDrag(event)) setDropTarget(true);
  });
  drivePanel.addEventListener("dragleave", (event) => {
    if (!drivePanel.contains(event.relatedTarget)) setDropTarget(false);
  });
  drivePanel.addEventListener("drop", handleFileDrop);
}
