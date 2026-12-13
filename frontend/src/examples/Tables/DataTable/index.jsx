/**
=========================================================
* Material Dashboard 2 React - v2.1.0
=========================================================

* Product Page: https://www.creative-tim.com/product/material-dashboard-react
* Copyright 2022 Creative Tim (https://www.creative-tim.com)

Coded by www.creative-tim.com

 =========================================================

* The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.
*/

import { useMemo, useEffect, useState, isValidElement, Children } from "react";

// prop-types is a library for typechecking of props
import PropTypes from "prop-types";


// @mui material components
import Table from "@mui/material/Table";
import TableBody from "@mui/material/TableBody";
import TableContainer from "@mui/material/TableContainer";
import TableRow from "@mui/material/TableRow";
import Icon from "@mui/material/Icon";
import Autocomplete from "@mui/material/Autocomplete";

// Material Dashboard 2 React components
import MDBox from "components/MDBox";
import MDTypography from "components/MDTypography";
import MDInput from "components/MDInput";
import MDPagination from "components/MDPagination";

// Material Dashboard 2 React example components
import DataTableHeadCell from "examples/Tables/DataTable/DataTableHeadCell";
import DataTableBodyCell from "examples/Tables/DataTable/DataTableBodyCell";

// The table rows hold React elements, so searching and sorting work on the
// text those elements render. (react-table v7, which did this before, does not
// support React 19.)
function textOf(node) {
  if (node === null || node === undefined || typeof node === "boolean") return "";
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(textOf).join(" ");
  if (isValidElement(node)) {
    const { children, label, title, name, description } = node.props;
    return [label, title, name, description, Children.toArray(children).map(textOf).join(" ")]
      .filter((v) => typeof v === "string" || typeof v === "number")
      .join(" ");
  }
  return "";
}

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });

function DataTable({
  entriesPerPage = { defaultValue: 10, entries: [5, 10, 15, 20, 25] },
  canSearch = false,
  showTotalEntries = true,
  table,
  pagination = { variant: "gradient", color: "info" },
  isSorted = true,
  noEndBorder = false,
}) {
  const defaultValue = entriesPerPage.defaultValue ? entriesPerPage.defaultValue : 10;
  const entries = entriesPerPage.entries
    ? entriesPerPage.entries.map((el) => el.toString())
    : ["5", "10", "15", "20", "25"];
  const columns = useMemo(() => table.columns, [table]);
  const data = useMemo(() => table.rows, [table]);

  const [pageSize, setPageSize] = useState(defaultValue || 10);
  const [pageIndex, setPageIndex] = useState(0);
  const [search, setSearch] = useState("");
  const [globalFilter, setGlobalFilter] = useState("");
  const [sortBy, setSortBy] = useState(null); // { id, desc }

  // Set the default value for the entries per page when it changes
  useEffect(() => setPageSize(defaultValue || 10), [defaultValue]);

  // Debounce the search input
  useEffect(() => {
    const t = setTimeout(() => setGlobalFilter(search.trim().toLowerCase()), 100);
    return () => clearTimeout(t);
  }, [search]);

  const rows = useMemo(() => {
    let result = data;
    if (globalFilter) {
      result = result.filter((row) =>
        columns.some((col) => textOf(row[col.accessor]).toLowerCase().includes(globalFilter))
      );
    }
    if (sortBy) {
      const sorted = [...result].sort((a, b) =>
        collator.compare(textOf(a[sortBy.id]), textOf(b[sortBy.id]))
      );
      result = sortBy.desc ? sorted.reverse() : sorted;
    }
    return result;
  }, [data, columns, globalFilter, sortBy]);

  const pageCount = Math.max(1, Math.ceil(rows.length / pageSize));
  const pageOptions = useMemo(() => Array.from({ length: pageCount }, (_, i) => i), [pageCount]);
  useEffect(() => {
    if (pageIndex > pageCount - 1) setPageIndex(pageCount - 1);
  }, [pageIndex, pageCount]);
  const page = rows.slice(pageIndex * pageSize, pageIndex * pageSize + pageSize);
  const canPreviousPage = pageIndex > 0;
  const canNextPage = pageIndex < pageCount - 1;
  const gotoPage = (index) => setPageIndex(Math.min(Math.max(Number(index) || 0, 0), pageCount - 1));
  const nextPage = () => gotoPage(pageIndex + 1);
  const previousPage = () => gotoPage(pageIndex - 1);

  // Clicking a header cycles: ascending, descending, unsorted.
  const toggleSort = (id) =>
    setSortBy((prev) => {
      if (!prev || prev.id !== id) return { id, desc: false };
      if (!prev.desc) return { id, desc: true };
      return null;
    });

  // Set the entries per page value based on the select value
  const setEntriesPerPage = (value) => {
    setPageSize(value);
    setPageIndex(0);
  };

  // Render the paginations
  const renderPagination = pageOptions.map((option) => (
    <MDPagination
      item
      key={option}
      onClick={() => gotoPage(Number(option))}
      active={pageIndex === option}
    >
      {option + 1}
    </MDPagination>
  ));

  // Customized page options starting from 1
  const customizedPageOptions = pageOptions.map((option) => option + 1);

  // Setting value for the pagination input (shown as 1-based)
  const handleInputPagination = ({ target: { value } }) => gotoPage(Number(value) - 1);

  // A function that sets the sorted value for the table
  const setSortedValue = (column) => {
    if (!isSorted) return false;
    if (sortBy && sortBy.id === column.accessor) return sortBy.desc ? "desc" : "asce";
    return "none";
  };

  // Setting the entries starting and ending points
  const entriesStart = rows.length === 0 ? 0 : pageIndex * pageSize + 1;
  const entriesEnd = Math.min(rows.length, (pageIndex + 1) * pageSize);

  return (
    <TableContainer sx={{ boxShadow: "none" }}>
      {entriesPerPage || canSearch ? (
        <MDBox display="flex" justifyContent="space-between" alignItems="center" p={3}>
          {entriesPerPage && (
            <MDBox display="flex" alignItems="center">
              <Autocomplete
                disableClearable
                value={pageSize.toString()}
                options={entries}
                onChange={(event, newValue) => {
                  setEntriesPerPage(parseInt(newValue, 10));
                }}
                size="small"
                sx={{ width: "5rem" }}
                renderInput={(params) => <MDInput {...params} />}
              />
              <MDTypography variant="caption" color="secondary">
                &nbsp;&nbsp;entries per page
              </MDTypography>
            </MDBox>
          )}
          {canSearch && (
            <MDBox width="12rem" ml="auto">
              <MDInput
                placeholder="Search..."
                value={search}
                size="small"
                fullWidth
                onChange={({ currentTarget }) => {
                  setSearch(currentTarget.value);
                  setPageIndex(0);
                }}
              />
            </MDBox>
          )}
        </MDBox>
      ) : null}
      <Table>
        <MDBox component="thead">
          <TableRow>
            {columns.map((column) => (
              <DataTableHeadCell
                key={column.accessor}
                onClick={isSorted ? () => toggleSort(column.accessor) : undefined}
                width={column.width ? column.width : "auto"}
                align={column.align ? column.align : "left"}
                sorted={setSortedValue(column)}
              >
                {column.Header}
              </DataTableHeadCell>
            ))}
          </TableRow>
        </MDBox>
        <TableBody>
          {page.map((row, key) => (
            // eslint-disable-next-line react/no-array-index-key
            <TableRow key={pageIndex * pageSize + key}>
              {columns.map((column) => (
                <DataTableBodyCell
                  key={column.accessor}
                  noBorder={noEndBorder && page.length - 1 === key}
                  align={column.align ? column.align : "left"}
                >
                  {row[column.accessor]}
                </DataTableBodyCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>

      <MDBox
        display="flex"
        flexDirection={{ xs: "column", sm: "row" }}
        justifyContent="space-between"
        alignItems={{ xs: "flex-start", sm: "center" }}
        p={!showTotalEntries && pageOptions.length === 1 ? 0 : 3}
      >
        {showTotalEntries && (
          <MDBox mb={{ xs: 3, sm: 0 }}>
            <MDTypography variant="button" color="secondary" fontWeight="regular">
              Showing {entriesStart} to {entriesEnd} of {rows.length} entries
            </MDTypography>
          </MDBox>
        )}
        {pageOptions.length > 1 && (
          <MDPagination
            variant={pagination.variant ? pagination.variant : "gradient"}
            color={pagination.color ? pagination.color : "info"}
          >
            {canPreviousPage && (
              <MDPagination item onClick={() => previousPage()}>
                <Icon sx={{ fontWeight: "bold" }}>chevron_left</Icon>
              </MDPagination>
            )}
            {renderPagination.length > 6 ? (
              <MDBox width="5rem" mx={1}>
                <MDInput
                  slotProps={{
                    htmlInput: { type: "number", min: 1, max: customizedPageOptions.length },
                  }}
                  value={customizedPageOptions[pageIndex]}
                  onChange={handleInputPagination}
                />
              </MDBox>
            ) : (
              renderPagination
            )}
            {canNextPage && (
              <MDPagination item onClick={() => nextPage()}>
                <Icon sx={{ fontWeight: "bold" }}>chevron_right</Icon>
              </MDPagination>
            )}
          </MDPagination>
        )}
      </MDBox>
    </TableContainer>
  );
}


// Typechecking props for the DataTable
DataTable.propTypes = {
  entriesPerPage: PropTypes.oneOfType([
    PropTypes.shape({
      defaultValue: PropTypes.number,
      entries: PropTypes.arrayOf(PropTypes.number),
    }),
    PropTypes.bool,
  ]),
  canSearch: PropTypes.bool,
  showTotalEntries: PropTypes.bool,
  table: PropTypes.objectOf(PropTypes.array).isRequired,
  pagination: PropTypes.shape({
    variant: PropTypes.oneOf(["contained", "gradient"]),
    color: PropTypes.oneOf([
      "primary",
      "secondary",
      "info",
      "success",
      "warning",
      "error",
      "dark",
      "light",
    ]),
  }),
  isSorted: PropTypes.bool,
  noEndBorder: PropTypes.bool,
};

export default DataTable;
