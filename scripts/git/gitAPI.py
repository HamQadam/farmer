import os
import shutil
import difflib
import yaml
from pathlib import Path
import logging

logging.basicConfig(level=logging.INFO, format='[%(levelname)s] %(message)s')
logger = logging.getLogger(__name__)

def apply_patch(path: Path, diff: str):
    original = path.read_text(encoding='utf-8') if path.exists() else ""
    patched_lines = list(difflib.restore(diff.splitlines(), 2))
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("".join(patched_lines), encoding='utf-8')
    logger.info(f"✅ Patched: {path}")

def apply_changes(change_file: str, dry_run: bool = False):
    path = Path(change_file)
    if not path.exists():
        logger.error(f"Change file does not exist: {path}")
        return

    with path.open('r', encoding='utf-8') as f:
        data = yaml.safe_load(f)

    changes = data.get("changes", [])
    base_dir = Path.cwd()
    logger.info(f"Applying changes to: {base_dir}")

    for change in changes:
        rel_path = Path(change['path'])
        abs_path = base_dir / rel_path
        change_type = change['type']

        if change_type == 'delete':
            if abs_path.exists():
                logger.info(f"🗑️ Deleting {abs_path}")
                if not dry_run:
                    abs_path.unlink()
            else:
                logger.warning(f"File to delete not found: {abs_path}")

        elif change_type == 'create':
            logger.info(f"📝 Creating {abs_path}")
            if not dry_run:
                abs_path.parent.mkdir(parents=True, exist_ok=True)
                abs_path.write_text(change['content'], encoding='utf-8')

        elif change_type == 'patch':
            logger.info(f"🔧 Patching {abs_path}")
            if not dry_run:
                apply_patch(abs_path, change['diff'])

        else:
            logger.warning(f"Unknown change type: {change_type}")

    logger.info("🎯 Change application complete." if not dry_run else "✅ Dry run complete. No changes were made.")

if __name__ == '__main__':
    import argparse
    parser = argparse.ArgumentParser(description='Apply changes from YAML diff file.')
    parser.add_argument('change_file', help='Path to YAML change file')
    parser.add_argument('--dry-run', action='store_true', help='Simulate only, do not write files')
    args = parser.parse_args()
    apply_changes(args.change_file, dry_run=args.dry_run)

