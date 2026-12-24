const dashboardTabs = {
  drive: {
    button: document.getElementById("dashboardTabDrive"),
    panel: document.getElementById("drivePanel"),
  },
  groups: {
    button: document.getElementById("dashboardTabGroups"),
    panel: document.getElementById("groupsPanel"),
  },
};
const driveActions = document.getElementById("driveActions");

const groupsListView = document.getElementById("groupsListView");
const createGroupForm = document.getElementById("createGroupForm");
const newGroupNameInput = document.getElementById("newGroupNameInput");
const newGroupNameError = document.getElementById("newGroupNameError");
const createGroupSubmitBtn = document.getElementById("createGroupSubmitBtn");
const groupsLoading = document.getElementById("groupsLoading");
const groupsEmpty = document.getElementById("groupsEmpty");
const groupsList = document.getElementById("groupsList");

const groupDetailView = document.getElementById("groupDetailView");
const groupBackBtn = document.getElementById("groupBackBtn");
const groupDetailName = document.getElementById("groupDetailName");
const groupDetailMeta = document.getElementById("groupDetailMeta");
const addMemberForm = document.getElementById("addMemberForm");
const newMemberEmailInput = document.getElementById("newMemberEmailInput");
const newMemberEmailError = document.getElementById("newMemberEmailError");
const addMemberSubmitBtn = document.getElementById("addMemberSubmitBtn");
const groupMembersList = document.getElementById("groupMembersList");
const removeMemberDialog = document.getElementById("removeMemberDialog");
const removeMemberText = document.getElementById("removeMemberText");

let openGroupId = null;
let groupsRequestId = 0;

const groupUrl = (groupId) => `/api/groups/${encodeURIComponent(groupId)}`;
const memberCountText = (addedCount) => {
  const total = addedCount + 1;
  return `${total} ${total === 1 ? "member" : "members"}`;
};

function switchDashboardTab(tab) {
  Object.entries(dashboardTabs).forEach(([name, { button, panel }]) => {
    const active = name === tab;
    button.classList.toggle("active", active);
    button.setAttribute("aria-selected", String(active));
    panel.classList.toggle("hidden", !active);
  });
  driveActions.classList.toggle("hidden", tab !== "drive");
}

function resetAddMemberForm() {
  addMemberForm.reset();
  setFieldError(newMemberEmailInput, newMemberEmailError, "");
}

function showGroupsListView() {
  openGroupId = null;
  groupDetailView.classList.add("hidden");
  groupsListView.classList.remove("hidden");
  groupMembersList.innerHTML = "";
  resetAddMemberForm();
}

function clearGroups() {
  removeMemberDialog.close();
  groupsRequestId += 1;
  showGroupsListView();
  groupsList.innerHTML = "";
  groupsEmpty.classList.add("hidden");
  groupsLoading.classList.add("hidden");
  createGroupForm.reset();
  setFieldError(newGroupNameInput, newGroupNameError, "");
  switchDashboardTab("drive");
}

async function loadGroups() {
  const requestId = ++groupsRequestId;
  showGroupsListView();
  groupsList.innerHTML = "";
  groupsEmpty.classList.add("hidden");
  groupsLoading.classList.remove("hidden");

  try {
    const { ok, status, data } = await apiJson("/api/groups", { token: session.token });
    if (requestId !== groupsRequestId) return;
    if (status === 401) {
      handleSessionExpired();
    } else if (ok) {
      renderGroups(data.groups || []);
    } else if (status !== 429) {
      showAlert("danger", "Error Loading Groups", data.message || "Could not load your groups.");
    }
  } catch {
    if (requestId === groupsRequestId) {
      showAlert("danger", "Connection Error", "Could not load your groups.");
    }
  } finally {
    if (requestId === groupsRequestId) groupsLoading.classList.add("hidden");
  }
}

function renderGroups(groups) {
  groupsEmpty.classList.toggle("hidden", groups.length > 0);
  groups.forEach((group) => {
    const left = document.createElement("span");
    left.className = "item-left";
    left.append(
      textElement("span", "item-name", group.name),
      textElement(
        "span",
        `role-pill ${group.isOwner ? "role-admin" : "role-user"}`,
        group.isOwner ? "Owner" : "Member",
      ),
    );

    const row = document.createElement("button");
    row.type = "button";
    row.className = "storage-item-row folder-row group-row";
    row.append(left, textElement("span", "item-meta", memberCountText(group.memberCount)));
    row.addEventListener("click", () => {
      hideAlert();
      openGroup(group.id);
    });
    groupsList.appendChild(row);
  });
}

async function openGroup(groupId) {
  const requestId = ++groupsRequestId;
  try {
    const { ok, status, data } = await apiJson(groupUrl(groupId), { token: session.token });
    if (requestId !== groupsRequestId) return;
    if (status === 401) {
      handleSessionExpired();
    } else if (ok) {
      renderGroup(data.group, data.members || []);
    } else if (status === 404) {
      await loadGroups();
      showAlert("warning", "Group Not Available", "This group no longer exists or you are not in it any more.");
    } else if (status !== 429) {
      showAlert("danger", "Error Loading Group", data.message || "Could not load the group.");
    }
  } catch {
    if (requestId === groupsRequestId) {
      showAlert("danger", "Connection Error", "Could not load the group.");
    }
  }
}

function renderGroup(group, members) {
  const justOpened = openGroupId !== group.id;
  openGroupId = group.id;
  groupsListView.classList.add("hidden");
  groupDetailView.classList.remove("hidden");

  groupDetailName.textContent = group.name;
  groupDetailMeta.textContent =
    `${memberCountText(members.length)} • Created ${formatDateTime(group.createdAt)}`;
  addMemberForm.classList.toggle("hidden", !group.isOwner);

  groupMembersList.innerHTML = "";
  groupMembersList.appendChild(ownerRow(group));
  members.forEach((member) => groupMembersList.appendChild(memberRow(group, member)));
  if (justOpened) groupDetailName.focus();
}

function ownerRow(group) {
  const fullName = `${group.ownerFirstName} ${group.ownerLastName}`.trim();
  const name = fullName || group.ownerEmail;

  const nameLine = document.createElement("div");
  nameLine.className = "admin-user-name-line";
  nameLine.append(
    textElement("span", "admin-user-name", group.isOwner ? `${name} (you)` : name),
    textElement("span", "role-pill role-admin", "Owner"),
  );

  const info = document.createElement("div");
  info.className = "admin-user-info";
  info.append(nameLine);
  if (fullName) info.append(textElement("div", "admin-user-email", group.ownerEmail));

  const row = document.createElement("div");
  row.className = "storage-item-row";
  row.append(info);
  return row;
}

function memberRow(group, member) {
  const fullName = `${member.firstName} ${member.lastName}`.trim() || member.email;

  const info = document.createElement("div");
  info.className = "admin-user-info";
  info.append(
    textElement("div", "admin-user-name", fullName),
    textElement("div", "admin-user-email", member.email),
  );

  const right = document.createElement("div");
  right.className = "item-right";
  right.append(textElement("span", "item-meta", `Added ${formatDateTime(member.addedAt)}`));
  if (group.isOwner) {
    const removeBtn = textElement("button", "btn-danger-sm", "Remove");
    removeBtn.type = "button";
    removeBtn.setAttribute("aria-label", `Remove ${fullName}`);
    removeBtn.addEventListener("click", () => handleRemoveMember(group, member, removeBtn));
    right.append(removeBtn);
  }

  const row = document.createElement("div");
  row.className = "storage-item-row";
  row.append(info, right);
  return row;
}

async function handleCreateGroupSubmit(event) {
  event.preventDefault();
  hideAlert();

  const name = newGroupNameInput.value.trim();
  const problem = Validation.groupName(name);
  setFieldError(newGroupNameInput, newGroupNameError, problem);
  if (problem) return;

  setButtonBusy(createGroupSubmitBtn, true);
  try {
    const { status, data } = await apiJson("/api/groups", {
      method: "POST",
      token: session.token,
      body: { name },
    });
    if (status === 201) {
      createGroupForm.reset();
      await openGroup(data.id);
      showAlert("success", "Group Created", `Group "${data.name}" was created. You can add members now.`);
    } else if (status === 401) {
      handleSessionExpired();
    } else if (status !== 429) {
      setFieldError(newGroupNameInput, newGroupNameError, data.message || "Could not create the group.");
    }
  } catch {
    showAlert("danger", "Connection Error", "Could not reach the server. The group may not have been created.");
  } finally {
    setButtonBusy(createGroupSubmitBtn, false);
  }
}

async function handleAddMemberSubmit(event) {
  event.preventDefault();
  hideAlert();

  const groupId = openGroupId;
  const email = newMemberEmailInput.value.trim();
  const problem = Validation.email(email, EMAIL_REGEX);
  setFieldError(newMemberEmailInput, newMemberEmailError, problem);
  if (problem || !groupId) return;

  setButtonBusy(addMemberSubmitBtn, true);
  try {
    const { status, data } = await apiJson(`${groupUrl(groupId)}/members`, {
      method: "POST",
      token: session.token,
      body: { email },
    });
    if (status === 401) {
      handleSessionExpired();
    } else if (status === 201) {
      if (openGroupId === groupId) {
        resetAddMemberForm();
        await openGroup(groupId);
      }
      showAlert("success", "Member Added", `${data.email} was added to the group.`);
    } else if (status !== 429 && openGroupId === groupId) {
      setFieldError(newMemberEmailInput, newMemberEmailError, data.message || "Could not add this member.");
    }
  } catch {
    showAlert("danger", "Connection Error", "Could not reach the server. The member may not have been added.");
  } finally {
    setButtonBusy(addMemberSubmitBtn, false);
  }
}

function confirmRemoveMember(group, member) {
  removeMemberText.textContent = `${member.email} will no longer be in the group "${group.name}".`;
  removeMemberDialog.returnValue = "";
  removeMemberDialog.showModal();
  return new Promise((resolve) => {
    removeMemberDialog.addEventListener(
      "close",
      () => resolve(removeMemberDialog.returnValue === "remove"),
      { once: true },
    );
  });
}

async function handleRemoveMember(group, member, button) {
  if (!(await confirmRemoveMember(group, member))) return;
  hideAlert();

  button.disabled = true;
  try {
    const { ok, status, data } = await apiJson(
      `${groupUrl(group.id)}/members/${encodeURIComponent(member.userId)}`,
      { method: "DELETE", token: session.token },
    );
    if (status === 401) {
      handleSessionExpired();
      return;
    }
    if (status === 429) return;
    if (openGroupId === group.id) await openGroup(group.id);
    if (ok) {
      showAlert("success", "Member Removed", `${member.email} is no longer in the group.`);
    } else {
      showAlert("danger", "Member Not Removed", data.message || "Please try again.");
    }
  } catch {
    showAlert("danger", "Connection Error", "Could not reach the server. The member may not have been removed.");
  } finally {
    button.disabled = false;
  }
}

function initGroupFeatures() {
  removeMemberDialog.addEventListener("click", (event) => {
    if (event.target === removeMemberDialog) removeMemberDialog.close();
  });
  dashboardTabs.drive.button.addEventListener("click", () => {
    hideAlert();
    switchDashboardTab("drive");
  });
  dashboardTabs.groups.button.addEventListener("click", () => {
    hideAlert();
    switchDashboardTab("groups");
    loadGroups();
  });
  quotaRequestOpenBtn.addEventListener("click", () => switchDashboardTab("drive"));
  groupBackBtn.addEventListener("click", () => {
    hideAlert();
    loadGroups();
  });
  createGroupForm.addEventListener("submit", handleCreateGroupSubmit);
  addMemberForm.addEventListener("submit", handleAddMemberSubmit);
  newGroupNameInput.addEventListener("input", () => setFieldError(newGroupNameInput, newGroupNameError, ""));
  newMemberEmailInput.addEventListener("input", () => setFieldError(newMemberEmailInput, newMemberEmailError, ""));
}
