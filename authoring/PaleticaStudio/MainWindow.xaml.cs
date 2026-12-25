using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using Microsoft.Win32;
using PaleticaStudio.Core;
using PaleticaStudio.Views;
namespace PaleticaStudio;

public partial class MainWindow : Window
{
    RecipeCatalog catalog=new();
    readonly ObservableCollection<Swatch> palette=[];
    readonly List<Draft> undo=[];
    BitmapSource? source,workImage;
    byte[] sourcePng=[];
    string sourceName="",projectPath="";
    Draft? draft;
    CropBox? workCrop;
    EditorOptions activeOptions=new();
    bool ready,suppress,busy,dirty,needsGenerate,closeAfter;
    int lastNumber=7,selectedPixel=-1,selectedOverride=-1;
    int[] selectedPixels=[];
    CancellationTokenSource? cancellation;

    public MainWindow()
    {
        InitializeComponent();PaletteList.ItemsSource=palette;MergeBox.ItemsSource=palette;PatchColourBox.ItemsSource=palette;
        ready=true;CatalogInfo.Text=$"{catalog.Rows.Count} рецептов в двух встроенных таблицах. Новые таблицы можно импортировать.";
        Number_Changed(this,null!);RefreshAll();Closing+=ClosingWindow;PreviewKeyDown+=Keys;
    }
    EditorOptions ReadOptions()
    {
        if(!int.TryParse(NumberBox.Text,out int number)||number<1||number>1000000)throw new FormatException("Введите номер уровня от 1 до 1000000.");
        return new(){Number=number,Id=IdBox.Text.Trim(),ColourCount=(int)CountSlider.Value,MinArea=NoiseSlider.Value,SmoothIterations=(int)SmoothSlider.Value,ContourTolerance=ToleranceSlider.Value,AutoDirection=AutoDirectionBox.IsChecked==true,AnalysisSide=int.Parse(((ComboBoxItem)ResolutionBox.SelectedItem).Tag.ToString()!,CultureInfo.InvariantCulture)};
    }
    void ApplyOptions(EditorOptions options)
    {
        suppress=true;NumberBox.Text=options.Number.ToString();lastNumber=options.Number;IdBox.Text=options.Id;
        CountSlider.Maximum=50;CountSlider.Value=Math.Clamp(options.ColourCount,2,(int)CountSlider.Maximum);
        NoiseSlider.Value=options.MinArea;SmoothSlider.Value=options.SmoothIterations;ToleranceSlider.Value=options.ContourTolerance;AutoDirectionBox.IsChecked=options.AutoDirection;
        ResolutionBox.SelectedItem=ResolutionBox.Items.Cast<ComboBoxItem>().FirstOrDefault(v=>v.Tag.ToString()==options.AnalysisSide.ToString())??ResolutionBox.Items[0];suppress=false;UpdateRule();
    }
    void UpdateRule()
    {
        if(!int.TryParse(NumberBox.Text,out int number)||number<1)return;var rule=Difficulty.For(number);
        RuleInfo.Text="2–50 оттенков · 2–5 красок в смеси · до 30 порций";CountText.Text=((int)CountSlider.Value).ToString();
    }
    void Number_Changed(object sender,TextChangedEventArgs e)
    {
        if(!ready||suppress)return;
        if(int.TryParse(NumberBox.Text,out int n)&&n>0)
        {
            suppress=true;if(IdBox.Text==$"level_{lastNumber:000}")IdBox.Text=$"level_{n:000}";lastNumber=n;
            CountSlider.Maximum=50;if(CountSlider.Value>CountSlider.Maximum)CountSlider.Value=CountSlider.Maximum;suppress=false;UpdateRule();
        }
        MarkDirty();RefreshStatus();
    }
    void Identity_Changed(object sender,TextChangedEventArgs e){if(ready&&!suppress){MarkDirty();RefreshStatus();}}
    void Settings_Changed(object sender,RoutedPropertyChangedEventArgs<double> e){if(ready&&!suppress){CountText.Text=((int)CountSlider.Value).ToString();MarkSettings();}}
    void Settings_ChangedSimple(object sender,RoutedEventArgs e){if(ready&&!suppress)MarkSettings();}
    void Resolution_Changed(object sender,SelectionChangedEventArgs e){if(ready&&!suppress)MarkSettings();}
    void MarkSettings(){if(draft!=null){needsGenerate=true;ProgressText.Text="Настройки изменены. Нажмите «Подобрать схему».";}MarkDirty();RefreshStatus();}
    void MarkDirty(){dirty=true;Title="Paletica Studio — редактор уровней •";}
    void Error(Exception e){StatusText.Text=e.Message;MessageBox.Show(this,e.Message,"Paletica Studio",MessageBoxButton.OK,MessageBoxImage.Warning);}
    void SetBusy(bool value)
    {
        busy=value;foreach(var control in new Control[]{OpenImageButton,OpenProjectButton,SaveProjectButton,GitButton,PublishButton,GenerateButton,CropButton,ImportCsvButton,InspectorTabs,NumberBox,IdBox,CountSlider,NoiseSlider,SmoothSlider,ToleranceSlider,ResolutionBox,AutoDirectionBox})control.IsEnabled=!value;
        CropCanvas.IsEnabled=!value;ResultCanvas.IsEnabled=!value;CancelButton.Visibility=value?Visibility.Visible:Visibility.Collapsed;RefreshStatus();
    }
    async Task<bool> Operation(Func<CancellationToken,Task> action)
    {
        if(busy)return false;cancellation=new();SetBusy(true);
        try{await action(cancellation.Token);return true;}
        catch(OperationCanceledException){ProgressText.Text="Расчёт остановлен. Предыдущий результат сохранён.";return false;}
        catch(Exception e){Error(e);return false;}
        finally{cancellation.Dispose();cancellation=null;SetBusy(false);if(closeAfter){closeAfter=false;_ = Dispatcher.BeginInvoke(Close);}}
    }
    void Commit(Draft candidate,bool remember=true)
    {
        if(remember&&draft!=null){undo.Add(draft);if(undo.Count>10)undo.RemoveAt(0);}draft=candidate;selectedPixel=-1;selectedPixels=[];selectedOverride=-1;MarkDirty();RefreshAll();
    }
    void RefreshAll()
    {
        int old=PaletteList.SelectedIndex;suppress=true;palette.Clear();if(draft!=null)foreach(var s in draft.Palette){s.Refresh();palette.Add(s);}PaletteList.SelectedIndex=palette.Count==0||old<0?-1:Math.Clamp(old,0,palette.Count-1);suppress=false;
        ResultCanvas.SetContent(draft,workImage);PaletteInfo.Text=draft==null?"Палитра появится после расчёта":$"{palette.Count} цветов · {draft.Regions.Count} областей";
        EmptyState.Visibility=source==null?Visibility.Visible:Visibility.Collapsed;UndoButton.IsEnabled=undo.Count>0&&!busy;
        CropButton.IsEnabled=source!=null&&!busy;SaveProjectButton.IsEnabled=source!=null&&!busy;
        SelectedPalette();RefreshStatus();
    }
    void RefreshStatus()
    {
        if(!ready)return;UndoButton.IsEnabled=undo.Count>0&&!busy;LockBox.IsEnabled=PaletteList.SelectedItem!=null&&!busy;SaveProjectButton.IsEnabled=source!=null&&!busy;CropButton.IsEnabled=source!=null&&!busy;GenerateButton.IsEnabled=source!=null&&!busy;ExportButton.IsEnabled=false;PublishButton.IsEnabled=false;EditColourButton.IsEnabled=PaletteList.SelectedItem!=null&&!busy;MergeButton.IsEnabled=draft?.Palette.Count>2&&PaletteList.SelectedIndex>=0&&MergeBox.SelectedIndex>=0&&!busy;ApplyPatchButton.IsEnabled=selectedPixels.Length>0&&!busy;
        if(busy){StatusText.Text="Расчёт… Изображение обрабатывается на этом компьютере.";return;}
        if(source==null){StatusText.Text="Офлайн · изображения остаются на компьютере";return;}
        if(draft==null){StatusText.Text="Выберите квадратный кадр и нажмите «Подобрать схему».";return;}
        if(needsGenerate){StatusText.Text="Кадр или настройки изменены — нужен новый расчёт.";return;}
        try
        {
            var issues=Storage.Validate(draft,ReadOptions(),catalog);ExportButton.IsEnabled=issues.Count==0;PublishButton.IsEnabled=issues.Count==0;
            if(issues.Count>0)StatusText.Text=issues[0];else StatusText.Text=$"Можно экспортировать · {draft.Palette.Count} оттенков · {draft.Regions.Count} областей · рецепты из таблиц";
        }
        catch(Exception e){StatusText.Text=e.Message;}
    }
    void Palette_SelectionChanged(object sender,SelectionChangedEventArgs e){if(ready&&!suppress){selectedPixels=[];selectedPixel=-1;selectedOverride=-1;SelectedPalette();RefreshStatus();}}
    void SelectedPalette()
    {
        suppress=true;var s=PaletteList.SelectedItem as Swatch;
        SelectedRecipe.Text=s==null?"Выберите цвет.":s.Summary;LockBox.IsChecked=s?.Locked??false;LockBox.IsEnabled=s!=null&&!busy;
        if(s!=null)MergeBox.SelectedItem=palette.FirstOrDefault(p=>p!=s);suppress=false;
        ResultCanvas.SelectColour(PaletteList.SelectedIndex);
        SelectedColourPreview.Background=s==null?System.Windows.Media.Brushes.Transparent:(SolidColorBrush)new BrushConverter().ConvertFromString(s.Hex)!;
        EditColourButton.IsEnabled=s!=null&&!busy;MergeButton.IsEnabled=s!=null&&draft?.Palette.Count>2&&MergeBox.SelectedIndex>=0&&!busy;

    }
    void MergeColour_Opened(object sender,EventArgs e)
    {
        if(ready&&!busy)ResultCanvas.SelectColour(MergeBox.SelectedIndex);
    }
    void MergeColour_Changed(object sender,SelectionChangedEventArgs e)
    {
        if(ready&&!suppress&&!busy&&InspectorTabs.SelectedIndex==0)ResultCanvas.SelectColour(MergeBox.SelectedIndex);
    }
    void PatchColour_Changed(object sender,SelectionChangedEventArgs e)
    {
        if(ready&&!suppress&&!busy&&selectedPixels.Length==0)ResultCanvas.SelectColour(PatchColourBox.SelectedIndex);
    }
    void ClearSelection_Click(object sender,RoutedEventArgs e)
    {
        PaletteList.SelectedIndex=-1;selectedPixels=[];selectedPixel=-1;selectedOverride=-1;ResultCanvas.ClearSelection();
        PatchInfo.Text="Нажмите на участок результата, чтобы изменить его цвет и кисть.";RefreshStatus();
    }
    void Lock_Changed(object sender,RoutedEventArgs e)
    {
        if(!ready||suppress||busy||draft==null||PaletteList.SelectedIndex<0)return;var candidate=draft.CopyForUndo();candidate.Regions=draft.Regions;candidate.Patches=draft.Patches;candidate.PatchIds=draft.PatchIds;
        candidate.Palette[PaletteList.SelectedIndex].Locked=LockBox.IsChecked==true;Commit(candidate);
    }
    async void OpenImage_Click(object sender,RoutedEventArgs e)
    {
        var dialog=new OpenFileDialog{Title="Открыть изображение",Filter="Изображения|*.png;*.jpg;*.jpeg;*.bmp;*.tif;*.tiff;*.gif|Все файлы|*.*"};
        if(dialog.ShowDialog(this)==true&&ConfirmDiscard())await LoadImageAsync(dialog.FileName);
    }
    public Task LoadImageAsync(string path)
    {
        try
        {
            source=Imaging.Load(path);sourcePng=Imaging.Png(source);sourceName=Path.GetFileName(path);draft=null;workImage=null;workCrop=null;projectPath="";undo.Clear();needsGenerate=false;
            CropCanvas.SetSource(source);ShowCrop();SourceInfo.Text=$"{sourceName}\n{source.PixelWidth} × {source.PixelHeight} px";MarkDirty();RefreshAll();
        }
        catch(Exception ex){Error(ex);}return Task.CompletedTask;
    }
    void Crop_Click(object sender,RoutedEventArgs e){if(source!=null)ShowCrop();}
    void ShowCrop(){CropCanvas.Visibility=Visibility.Visible;ResultCanvas.Visibility=Visibility.Collapsed;StageHint.Text="Перетащите кадр или его углы; колёсико изменяет размер.";}
    void CropCanvas_Changed(object? sender,EventArgs e){if(ready&&!suppress){if(draft!=null)needsGenerate=true;MarkDirty();ProgressText.Text=$"Кадр {CropCanvas.Crop.Side} × {CropCanvas.Crop.Side} px. Нажмите «Подобрать схему».";RefreshStatus();}}
    async void Generate_Click(object sender,RoutedEventArgs e)=>await GenerateAsync();
    public async Task GenerateAsync()
    {
        if(source==null||busy)return;
        if(draft?.Overrides.Count>0&&MessageBox.Show(this,"Новый расчёт заменит ручные настройки участков. Закреплённые цвета сохранятся. Продолжить?","Новая схема",MessageBoxButton.YesNo,MessageBoxImage.Question)!=MessageBoxResult.Yes)return;
        EditorOptions options;try{options=ReadOptions();}catch(Exception e){Error(e);return;}
        var crop=CropCanvas.Crop;BitmapSource cropped;ImagePixels pixels;try{cropped=Imaging.Crop(source,crop,options.AnalysisSide);pixels=Imaging.Pixels(cropped);}catch(Exception ex){Error(ex);return;}var locks=draft?.Palette.Where(s=>s.Locked).Select(s=>s.Copy()).ToArray()??[];
        var progress=new Progress<(double,string)>(v=>{Progress.Value=v.Item1;ProgressText.Text=v.Item2;});
        await Operation(async token=>
        {
            var result=await Task.Run(()=>Analyzer.Generate(pixels,options,catalog,locks,progress,token),token);
            activeOptions=options.Copy();workCrop=crop;workImage=cropped;undo.Clear();needsGenerate=false;Commit(result,false);ShowResult("result");
            int high=result.Palette.Count(s=>s.Error>10);ProgressText.Text=high>0?$"Готово. Оттенков с заметным отличием от исходника: {high}. Их можно заменить в палитре.":"Готово. Цвета и рецепты можно корректировать справа.";if(result.Warnings.Count>0)ProgressText.Text+=" "+string.Join(" ",result.Warnings.Distinct());
        });
    }
    void Cancel_Click(object sender,RoutedEventArgs e)=>cancellation?.Cancel();
    void ShowResult(string mode)
    {
        if(draft==null)return;CropCanvas.Visibility=Visibility.Collapsed;ResultCanvas.Visibility=Visibility.Visible;ResultCanvas.Mode=mode;ResultCanvas.InvalidateVisual();StageHint.Text="Колёсико — масштаб · средняя кнопка — сдвиг · нажмите на участок для правки. Фактуру рисует игра.";
    }
    void ResultMode_Click(object sender,RoutedEventArgs e)=>ShowResult("result");
    void CompareMode_Click(object sender,RoutedEventArgs e)=>ShowResult("compare");
    void OriginalMode_Click(object sender,RoutedEventArgs e)=>ShowResult("original");
    void Fit_Click(object sender,RoutedEventArgs e)=>ResultCanvas.Fit();
    void View_Changed(object sender,RoutedEventArgs e){if(ready){ResultCanvas.Contours=ContoursBox.IsChecked==true;ResultCanvas.Directions=DirectionsBox.IsChecked==true;ResultCanvas.BrushBoundaries=BrushBoundariesBox.IsChecked==true;ResultCanvas.InvalidateVisual();}}
    void EditColour_Click(object sender,RoutedEventArgs e)
    {
        if(draft==null||busy||PaletteList.SelectedIndex<0)return;EditorOptions options;try{options=ReadOptions();}catch(Exception ex){Error(ex);return;}int index=PaletteList.SelectedIndex;var s=draft.Palette[index];
        var dialog=new RecipeDialog(catalog,options.Number,s.Hex){Owner=this};if(dialog.ShowDialog()!=true||dialog.Selected==null)return;
        var candidate=draft.CopyForUndo();candidate.Regions=draft.Regions;candidate.Patches=draft.Patches;candidate.PatchIds=draft.PatchIds;
        candidate.Palette[index].Recipe=dialog.Selected;candidate.Palette[index].DesiredHex=dialog.DesiredHex;candidate.Palette[index].Locked=true;Commit(candidate);PaletteList.SelectedIndex=index;
    }
    void AddColour_Click(object sender,RoutedEventArgs e)
    {
        if(draft==null||busy)return;EditorOptions options;try{options=ReadOptions();}catch(Exception ex){Error(ex);return;}if(draft.Palette.Count>=Difficulty.For(options.Number).MaxColours){Error(new InvalidOperationException("В редакторе допустимо максимум 50 оттенков."));return;}
        var dialog=new RecipeDialog(catalog,options.Number,"#809A86"){Owner=this};if(dialog.ShowDialog()!=true||dialog.Selected==null)return;
        var candidate=draft.CopyForUndo();candidate.Regions=draft.Regions;candidate.Patches=draft.Patches;candidate.PatchIds=draft.PatchIds;
        int k=1;while(candidate.Palette.Any(s=>s.Id==$"s{k:00}"))k++;
        candidate.Palette.Add(new(){Id=$"s{k:00}",Recipe=dialog.Selected,DesiredHex=dialog.DesiredHex,SourceLab=ColourScience.ToLab(dialog.DesiredHex),Locked=true});Commit(candidate);PaletteList.SelectedIndex=palette.Count-1;
        suppress=true;CountSlider.Value=Math.Max(CountSlider.Value,palette.Count);suppress=false;CountText.Text=((int)CountSlider.Value).ToString();ProgressText.Text="Новая смесь закреплена. Назначьте её участку или запустите новый расчёт.";
    }
    async void Merge_Click(object sender,RoutedEventArgs e)
    {
        if(draft==null||busy||PaletteList.SelectedIndex<0||MergeBox.SelectedIndex<0)return;
        var candidate=draft.CopyForUndo();try{Analyzer.MergeColour(candidate,PaletteList.SelectedIndex,MergeBox.SelectedIndex);}catch(Exception ex){Error(ex);return;}
        await RebuildAsync(candidate);suppress=true;CountSlider.Value=Math.Max(2,palette.Count);suppress=false;CountText.Text=((int)CountSlider.Value).ToString();
    }
    async Task RebuildAsync(Draft candidate)
    {
        await Operation(async token=>{Progress.Value=.65;ProgressText.Text="Обновляем контуры…";await Task.Run(()=>Vectorizer.Rebuild(candidate,activeOptions,token),token);int pixel=InspectorTabs.SelectedIndex==1?selectedPixel:-1;Commit(candidate);if(pixel>=0)ResultCanvas_PixelPicked(ResultCanvas,new(pixel));Progress.Value=1;ProgressText.Text="Правка применена.";});
    }
    void Undo_Click(object sender,RoutedEventArgs e)
    {
        if(busy||undo.Count==0)return;draft=undo[^1];undo.RemoveAt(undo.Count-1);selectedPixels=[];selectedPixel=-1;MarkDirty();RefreshAll();
    }
}
